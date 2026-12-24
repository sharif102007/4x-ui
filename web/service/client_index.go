package service

import (
	"encoding/json"
	"github.com/sharif102007/4x-ui/v2/database"
	"github.com/sharif102007/4x-ui/v2/database/model"
	"github.com/sharif102007/4x-ui/v2/xray"
	"gorm.io/gorm"
	"strconv"
	"sync"
	"time"
)

type clientIndex struct {
	sub     map[string]string
	members map[string][]string
	limits  map[string]int
}

var cachedClients struct {
	sync.Mutex
	index    *clientIndex
	revision uint64
	expires  time.Time
}

// A snapshot is immutable. Read the database outside the cache mutex.
func loadClientIndex(tx *gorm.DB) (*clientIndex, error) {
	r := database.ConfigRevision.Load()
	c := &cachedClients
	c.Lock()
	if c.index != nil && r == c.revision && time.Now().Before(c.expires) {
		v := c.index
		c.Unlock()
		return v, nil
	}
	c.Unlock()
	var rows []model.Inbound
	if err := tx.Select("settings", "enable").Find(&rows).Error; err != nil {
		return nil, err
	}
	v := &clientIndex{map[string]string{}, map[string][]string{}, map[string]int{}}
	for _, row := range rows {
		var settings struct {
			Clients []struct {
				Email   string
				SubID   string
				LimitIP int
			}
		}
		if json.Unmarshal([]byte(row.Settings), &settings) != nil {
			continue
		}
		for _, client := range settings.Clients {
			if client.Email == "" {
				continue
			}
			if row.Enable && client.LimitIP > 0 {
				v.limits[client.Email] = client.LimitIP
			}
			if client.SubID != "" {
				v.sub[client.Email] = client.SubID
				v.members[client.SubID] = append(v.members[client.SubID], client.Email)
			}
		}
	}
	c.Lock()
	c.index = v
	c.revision = r
	c.expires = time.Now().Add(time.Minute)
	c.Unlock()
	return v, nil
}
func ClientIPLimits() (map[string]int, error) {
	index, err := loadClientIndex(database.GetDB())
	if err != nil {
		return nil, err
	}
	return index.limits, nil
}
func syncEnabled(tx *gorm.DB) (bool, error) {
	var settings []model.Setting
	if err := tx.Where("key IN ?", []string{"subEnable", "subSyncEnable"}).Find(&settings).Error; err != nil {
		return false, err
	}
	for _, v := range settings {
		on, err := strconv.ParseBool(v.Value)
		if err != nil || !on {
			return false, err
		}
	}
	return true, nil
}
func mergeSharedTraffic(members []string, rows, deltas map[string]*xray.ClientTraffic) {
	var up, down, du, dd int64
	for _, e := range members {
		if v := rows[e]; v != nil {
			up = max(up, v.Up)
			down = max(down, v.Down)
			if d := deltas[e]; d != nil {
				du += d.Up
				dd += d.Down
			}
		}
	}
	for _, e := range members {
		if v := rows[e]; v != nil {
			v.Up = up + du
			v.Down = down + dd
		}
	}
}
