// Copyright 2010 Rebel Media
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package collector

import (
	"encoding/json"

	"github.com/rebelcore/jellyfin_exporter/collector/utils"
)

type JellyfinUser struct {
	Name             string
	Id               string
	LastActivityDate string
	Policy           UserPolicy
}

type UserPolicy struct {
	IsDisabled               bool
	IsAdministrator          bool
	EnabledFolders           []string
	RemoteClientBitrateLimit *int64
}

func getJellyfinJSON[T any](url, token string) (T, error) {
	var result T
	body, err := utils.GetHTTP(url, token)
	if err != nil {
		return result, err
	}
	err = json.Unmarshal(body, &result)
	return result, err
}
