package places

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

// Bounds of an address search.
const (
	MaxAddressQuery = 100
	coordDecimals   = 7
	geocodePath     = "/map-geocode/v2/geocode"
	buildingName    = "BUILDING_NAME"
	maxLongitude    = 180
	maxLatitude     = 90
)

// Errors of the address search. Its limit is the store search's (ErrTooMany).
var (
	ErrNoMapKeys = &response.Error{Status: http.StatusServiceUnavailable, Code: "REVIEW048",
		Detail: "주소 검색을 쓸 수 없습니다. 잠시 뒤 다시 찾아 주세요."}
	ErrNaverMap = &response.Error{Status: http.StatusBadGateway, Code: "REVIEW049",
		Detail: "주소 검색이 답하지 않았습니다. 잠시 뒤 다시 시도해 주세요."}
)

// Address is one address Naver confirmed: the lot address, the road address, the building's name
// when it has one, and the WGS84 longitude (Mapx) and latitude (Mapy) as a review's place keeps them.
type Address struct {
	Address     string `json:"address"`
	RoadAddress string `json:"roadAddress"`
	Building    string `json:"building"`
	Mapx        string `json:"mapx"`
	Mapy        string `json:"mapy"`
}

/*
SearchAddress looks query up as an address for the member user: 1 to MaxAddressQuery characters on
one line (400), the map keys must be set (503 REVIEW048, whatever the search keys are), and Naver
must answer (502 REVIEW049). It shares the store search's limit (429 REVIEW032) and, like it, counts
only the searches Naver answered. It returns at most Display addresses; no match is an empty list.
*/
func (s *Service) SearchAddress(ctx context.Context, user, query string) ([]Address, error) {
	query, ok := oneLine(query, MaxAddressQuery)
	if !ok {
		return nil, badQuery(fmt.Sprintf("주소를 한 줄로 1자부터 %d자까지 넣어 주세요.", MaxAddressQuery))
	}
	if !s.maps.ready() {
		return nil, ErrNoMapKeys
	}
	at, ok := s.allow(user)
	if !ok {
		return nil, ErrTooMany
	}
	found, err := s.geocode(ctx, query)
	if err != nil {
		s.release(user, at)
		logFailure(ctx, "[places] 네이버 주소 검색 실패", err)
		return nil, ErrNaverMap
	}
	out := []Address{}
	for _, g := range found {
		if a, ok := g.address(); ok {
			out = append(out, a)
		}
		if len(out) == Display {
			break
		}
	}
	return out, nil
}

/* geocoded is one result of the geocoding. x is the longitude and y the latitude, as text. */
type geocoded struct {
	RoadAddress  string    `json:"roadAddress"`
	JibunAddress string    `json:"jibunAddress"`
	Elements     []element `json:"addressElements"`
	X            string    `json:"x"`
	Y            string    `json:"y"`
}

/* element is one part of an address. Naver's field table calls its kinds "type" and its example "types", so both are read. */
type element struct {
	Type     []string `json:"type"`
	Types    []string `json:"types"`
	LongName string   `json:"longName"`
}

/* geocodeStatus is the shape of a status that may go to the log. */
var geocodeStatus = regexp.MustCompile(`^[A-Z_]{1,20}$`)

/* geocode gives the results as they came. A 200 answer whose status is not OK is a failure, not an empty list. */
func (s *Service) geocode(ctx context.Context, query string) ([]geocoded, error) {
	var body struct {
		Status    string     `json:"status"`
		Addresses []geocoded `json:"addresses"`
	}
	if err := s.call(ctx, s.maps, geocodePath, url.Values{"query": {query}, "count": {strconv.Itoa(Display)}}, &body); err != nil {
		return nil, err
	}
	if body.Status != "OK" {
		e := &hubError{status: http.StatusOK}
		if geocodeStatus.MatchString(body.Status) {
			e.code = body.Status
		}
		return nil, e
	}
	return body.Addresses, nil
}

/*
address cleans a result the way a store's is, so its fields fit a review's place as they are. Naver
ends both addresses with the building's name; it is taken off so that it only stands in Building.
A result with neither address is skipped.
*/
func (g geocoded) address() (Address, bool) {
	building := g.building()
	a := Address{
		Address:     cut(withoutBuilding(clean(g.JibunAddress), building), blocks.MaxPlaceAddress),
		RoadAddress: cut(withoutBuilding(clean(g.RoadAddress), building), blocks.MaxPlaceAddress),
		Building:    cut(building, blocks.MaxPlaceName),
	}
	if a.Address == "" && a.RoadAddress == "" {
		return Address{}, false
	}
	if x, y := shortCoord(g.X, maxLongitude), shortCoord(g.Y, maxLatitude); x != "" && y != "" {
		a.Mapx, a.Mapy = x, y
	}
	return a, true
}

func (g geocoded) building() string {
	for _, e := range g.Elements {
		if slices.Contains(e.Type, buildingName) || slices.Contains(e.Types, buildingName) {
			return clean(e.LongName)
		}
	}
	return ""
}

/* lotNumber is a name that reads as the number of an address: 10, 10-3, 산 10-3, 10번지. */
var lotNumber = regexp.MustCompile(`^(산 ?)?[0-9]+(-[0-9]+)?(번지)?$`)

/*
withoutBuilding takes the building's name off the end of address when it stands there as words of
its own after something else. A name that reads as a number stays, as it may be the address's own.
*/
func withoutBuilding(address, building string) string {
	if building == "" || lotNumber.MatchString(building) {
		return address
	}
	if rest, ok := strings.CutSuffix(address, " "+building); ok && rest != "" {
		return rest
	}
	return address
}

var degrees = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

/*
shortCoord cuts a coordinate to coordDecimals decimals (about a centimeter), so it fits
blocks.MaxPlaceCoord. One that is not a plain number of degrees from -most to most is empty.
*/
func shortCoord(s string, most float64) string {
	s = strings.TrimSpace(s)
	if v, err := strconv.ParseFloat(s, 64); err != nil || !degrees.MatchString(s) || v < -most || v > most {
		return ""
	}
	if whole, decimals, ok := strings.Cut(s, "."); ok && len(decimals) > coordDecimals {
		s = whole + "." + decimals[:coordDecimals]
	}
	if len(s) > blocks.MaxPlaceCoord {
		return ""
	}
	return s
}
