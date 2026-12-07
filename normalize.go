package onlineproxy

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// Client-side normalisation of server quirks and request encoding shared by the sections.

// listOf decodes a JSON array as is, and an object with numeric keys (`{"0":"RU","2":"BG"}`, PHP's array_unique)
// as the list of its values in document order. null is an empty list.
type listOf[T any] []T

func (l *listOf[T]) UnmarshalJSON(b []byte) error {
	out := []T{}
	t := bytes.TrimSpace(b)
	switch {
	case len(t) == 0 || string(t) == "null":
	case t[0] == '[':
		if err := json.Unmarshal(t, &out); err != nil {
			return err
		}
	case t[0] == '{':
		dec := json.NewDecoder(bytes.NewReader(t))
		if _, err := dec.Token(); err != nil { // {
			return err
		}
		for dec.More() {
			if _, err := dec.Token(); err != nil { // key
				return err
			}
			var v T
			if err := dec.Decode(&v); err != nil {
				return err
			}
			out = append(out, v)
		}
	default:
		return fmt.Errorf("onlineproxy: want a list, got %.20s", t)
	}
	*l = out
	return nil
}

// wireFilter is the wire form of a filter in a JSON body (`{"geo_country": [...], …, "city_rotation": true}`).
type wireFilter struct {
	GeoCountry   []string `json:"geo_country,omitempty"`
	GeoRegion    []string `json:"geo_region,omitempty"`
	GeoCity      []string `json:"geo_city,omitempty"`
	GeoOperator  []string `json:"geo_operator,omitempty"`
	Type         []string `json:"type,omitempty"`
	Protocol     []string `json:"protocol,omitempty"`
	CityRotation bool     `json:"city_rotation,omitempty"`
}

func (f ProxyFilter) wire() wireFilter {
	return wireFilter{
		GeoCountry: f.GeoCountry, GeoRegion: f.GeoRegion, GeoCity: f.GeoCity, GeoOperator: f.GeoOperator,
		Type: toStrings(f.Type), Protocol: toStrings(f.Protocol),
	}
}

// body is the filter for a JSON body: nil when empty, so `filters` is omitted.
func (f OrderFilter) body() *wireFilter {
	w := f.wire()
	w.CityRotation = f.CityRotation
	if w.isZero() {
		return nil
	}
	return &w
}

func (w wireFilter) isZero() bool {
	return len(w.GeoCountry)+len(w.GeoRegion)+len(w.GeoCity)+len(w.GeoOperator)+len(w.Type)+len(w.Protocol) == 0 && !w.CityRotation
}

// query adds the filter lists as `key[]=v` (prefix "filters" gives `filters[key][]=v`).
func (w wireFilter) query(p params, prefix string) params {
	key := func(k string) string {
		if prefix == "" {
			return k
		}
		return prefix + "[" + k + "]"
	}
	p = p.list(key("geo_country"), w.GeoCountry)
	p = p.list(key("geo_region"), w.GeoRegion)
	p = p.list(key("geo_city"), w.GeoCity)
	p = p.list(key("geo_operator"), w.GeoOperator)
	p = p.list(key("type"), w.Type)
	p = p.list(key("protocol"), w.Protocol)
	return p.flag(key("city_rotation"), w.CityRotation)
}

func toStrings[T ~string](values []T) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		out = append(out, string(v))
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ErrInvalidID is returned (wrapped) for a path id below 1: such a request is never sent.
var ErrInvalidID = errors.New("onlineproxy: id must be a positive integer")

func pathID(prefix string, id int64, suffix string) (string, error) {
	if id < 1 {
		return "", fmt.Errorf("%w, got %d", ErrInvalidID, id)
	}
	return fmt.Sprintf("%s%d%s", prefix, id, suffix), nil
}

// Ptr returns a pointer to v, for the optional fields where the zero value means something
// (`RotateIPFreq: onlineproxy.Ptr(0)` turns rotation off).
func Ptr[T any](v T) *T { return &v }
