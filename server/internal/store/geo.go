package store

import (
	"math"
	"sort"
	"time"
)

// HaversineKm returns great-circle distance in kilometers.
func HaversineKm(lat1, lng1, lat2, lng2 float64) float64 {
	const earth = 6371.0
	toRad := math.Pi / 180
	dLat := (lat2 - lat1) * toRad
	dLng := (lng2 - lng1) * toRad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*toRad)*math.Cos(lat2*toRad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earth * c
}

type GroupDistance struct {
	Group    CSGroup
	Distance float64
}

// RankGroupsByDistance returns groups nearest-first.
// Groups without coordinates are pushed to the end (stable by sort_order/name).
func RankGroupsByDistance(groups []CSGroup, lat, lng float64) []GroupDistance {
	out := make([]GroupDistance, 0, len(groups))
	hasUser := lat != 0 || lng != 0
	for _, g := range groups {
		d := math.Inf(1)
		if hasUser && (g.Lat != 0 || g.Lng != 0) {
			d = HaversineKm(lat, lng, g.Lat, g.Lng)
		}
		out = append(out, GroupDistance{Group: g, Distance: d})
	}
	sort.SliceStable(out, func(i, j int) bool {
		di, dj := out[i].Distance, out[j].Distance
		if math.IsInf(di, 1) != math.IsInf(dj, 1) {
			return !math.IsInf(di, 1)
		}
		if di != dj {
			return di < dj
		}
		if out[i].Group.SortOrder != out[j].Group.SortOrder {
			return out[i].Group.SortOrder < out[j].Group.SortOrder
		}
		return out[i].Group.Name < out[j].Group.Name
	})
	return out
}

// RankedGroupIDs returns only the group ids in nearest-first order.
func RankedGroupIDs(groups []CSGroup, lat, lng float64) []string {
	ranked := RankGroupsByDistance(groups, lat, lng)
	ids := make([]string, 0, len(ranked))
	for _, r := range ranked {
		ids = append(ids, r.Group.ID)
	}
	return ids
}

// ApplyGeoOffer sets nearest-first cascade fields on a queued session.
func ApplyGeoOffer(s *Session, groups []CSGroup) {
	ids := RankedGroupIDs(groups, s.UserLat, s.UserLng)
	if len(ids) == 0 {
		ids = []string{NormalizeGroupID(s.GroupID)}
	}
	s.RouteGroupIDs = ids
	s.RouteIndex = 0
	s.GroupID = NormalizeGroupID(ids[0])
	s.Skill = s.GroupID
	s.RouteOfferedAt = timeNowMilli()
}

// timeNowMilli is a tiny hook so geo helpers stay free of hub imports.
var timeNowMilli = func() int64 {
	return time.Now().UnixMilli()
}
