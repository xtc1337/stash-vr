package library

import (
	"context"
	"fmt"
	"github.com/mitchellh/mapstructure"
	"github.com/rs/zerolog/log"
	"stash-vr/internal/config"
	"stash-vr/internal/stash/gql"
	"strconv"
	"strings"
	"time"
)

type SITScript struct {
	Label string `json:"label"`
	Path  string `json:"path"`
}
type FindAllScripts struct {
	Scripts []SITScript `json:"scripts"`
}

func (libraryService *Service) GetScenes(ctx context.Context) (map[string]*VideoData, error) {
	res, err, _ := libraryService.single.Do("scenes", func() (interface{}, error) {
		start := time.Now()
		libraryService.muVdCache.RLock()
		toFetch := make([]int, 0, len(libraryService.vdCache))
		for k, vd := range libraryService.vdCache {
			if vd == nil {
				id, _ := strconv.Atoi(k)
				toFetch = append(toFetch, id)
			}
		}
		libraryService.muVdCache.RUnlock()

		if len(toFetch) > 0 {
			resp, err := gql.FindScenes(ctx, libraryService.StashClient, toFetch)
			if err != nil {
				return nil, fmt.Errorf("FindScenes: %w", err)
			}

			libraryService.muVdCache.Lock()
			for _, s := range resp.FindScenes.Scenes {
				vd := VideoData{SceneParts: &s.SceneParts}
				libraryService.decorateTags(&vd)
				libraryService.vdCache[s.Id] = &vd
			}
			libraryService.muVdCache.Unlock()
			elapsed := time.Since(start)
			log.Ctx(ctx).Trace().Int("fetched", len(toFetch)).Dur("ms", elapsed).Msg("Updated cache")
		} else {
			log.Ctx(ctx).Trace().Msg("Cache hit, no scenes to fetch")
		}
		return libraryService.snapshot(), nil
	})
	if err != nil {
		return nil, err
	}
	return res.(map[string]*VideoData), nil
}

func (libraryService *Service) GetScene(ctx context.Context, id string, forceFetch bool) (*VideoData, error) {
	if !forceFetch {
		libraryService.muVdCache.RLock()
		vd := libraryService.vdCache[id]
		libraryService.muVdCache.RUnlock()
		if vd != nil {
			log.Ctx(ctx).Trace().Str("id", id).Msg("Return scene from cache")
			return vd, nil
		}
	}
	vd, err := libraryService.fetchVideoData(ctx, id)
	if err != nil {
		return nil, err
	}
	libraryService.decorateTags(vd)
	libraryService.muVdCache.Lock()
	libraryService.vdCache[id] = vd
	libraryService.muVdCache.Unlock()
	log.Ctx(ctx).Trace().Str("id", id).Msg("Return scene from fetch")
	return vd, nil
}

func (libraryService *Service) fetchVideoData(ctx context.Context, id string) (*VideoData, error) {
	iid, _ := strconv.Atoi(id)
	sceneIds := []int{iid}
	resp, err := gql.FindScenes(ctx, libraryService.StashClient, sceneIds)
	if err != nil {
		return nil, fmt.Errorf("FindScenes: %w", err)
	}
	vd := VideoData{SceneParts: &resp.FindScenes.Scenes[0].SceneParts}
	return &vd, nil
}
func (libraryService *Service) FetchExtraScripts(ctx context.Context, id string) ([]SITScript, error) {

	keyResponse, err := gql.FindHandyKey(ctx, libraryService.StashClient)

	if err != nil {
		return nil, fmt.Errorf("FindScenes: %w", err)
	}
	handyKey := keyResponse.GetConfiguration().GetInterface().GetHandyKey()
	if handyKey == nil || *handyKey == "" {
		return nil, fmt.Errorf("FindScenes: %w", err)
	}
	origin := strings.ReplaceAll(config.Application().StashGraphQLUrl, "/graphql", "")
	findAllScriptsResponse, err := gql.FetchAllScripts(ctx, libraryService.StashClient, id, *handyKey, origin)
	if err != nil {
		return nil, fmt.Errorf("FetchAllScripts: %w", err)
	}
	raw := *findAllScriptsResponse.RunPluginOperation
	var fas FindAllScripts
	if err := mapstructure.Decode(raw, &fas); err != nil {
		return nil, fmt.Errorf("FindAllScripts unable to decode: %w", err)
	}
	return fas.Scripts, nil

}
