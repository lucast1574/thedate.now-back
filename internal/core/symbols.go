package core

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed lucide-symbols.json
var lucideNames []byte
var lucideSymbols = func() map[string]bool {
	var names []string
	if err := json.Unmarshal(lucideNames, &names); err != nil {
		panic(err)
	}
	symbols := make(map[string]bool, len(names))
	for _, name := range names {
		symbols[name] = true
	}
	return symbols
}()

func validFlyerIcon(name string) bool {
	return studioOrnaments[name] || sectionIcons[name] || (strings.HasPrefix(name, "lucide:") && lucideSymbols[strings.TrimPrefix(name, "lucide:")])
}
func validElementBinding(el FlyerElement) bool {
	switch el.Binding {
	case "":
	case "guest_name", "dress_code", "adults_notice", "restrictions", "couple_names", "event_title", "event_date", "countdown", "calendar_link", "rsvp_link":
		if el.Type != "text" {
			return false
		}
	case "gift_link":
		if el.Type != "text" || !ValidGiftLink(el.Link) {
			return false
		}
	case "location":
		if el.Type != "text" || !validLocationStyle(el.LocationStyle) || len(el.Address) > 500 || len(el.Link) > 2048 || (el.Link != "" && !GoogleMapsURL(el.Link) && !(el.EventBound && ValidHTTPSURL(el.Link))) {
			return false
		}
	case "map":
		if el.Type != "text" || el.LocationStyle != "" || el.Address != "" || (el.Link != "" && !GoogleMapsURL(el.Link)) {
			return false
		}
	default:
		return false
	}
	return (el.Binding == "gift_link" && el.LocationStyle == "" && el.Address == "") || el.Binding == "location" || el.Binding == "map" || (el.LocationStyle == "" && el.Address == "" && el.Link == "")
}

func validLocationStyle(style string) bool {
	switch style {
	case "icon", "label", "address", "icon-label", "icon-address", "label-address", "all":
		return true
	}
	return false
}

var studioOrnaments = map[string]bool{
	"art:floral-corner": true,
	"art:floral-stem":   true,
	"art:olive":         true,
	"art:wildflower":    true,
	"art:ribbon":        true,
	"art:cameo":         true,
	"art:deco":          true,
	"art:crest":         true,
	"art:orbit":         true,
	"art:ticket":        true,
	"art:burst":         true,
	"art:streamer":      true,
	"art:shell":         true,
	"art:tides":         true,
}
