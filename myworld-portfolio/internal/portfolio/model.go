// Package portfolio is a member's project portfolios and their links.
//
// Java counterpart: com.zemnnni.portfolio.domain.portfolio.
package portfolio

import (
	"net/http"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// ErrNotFound is PF001, the same code the Java PortfolioErrorCode used.
var ErrNotFound = &response.Error{Status: http.StatusNotFound, Code: "PF001", Detail: "포트폴리오를 찾을 수 없습니다."}

// Portfolio is one row of pf_portfolios.
type Portfolio struct {
	ID          string
	UserID      string
	Name        string
	Subtitle    *string
	Description *string
	TechStack   *string
	StartDt     *string
	EndDt       *string
	ProjectRole *string
	UseYn       string
	Creator     string
	CreateDt    time.Time
	Modifier    string
	ModifyDt    time.Time
}

// Link is one row of pf_portfolio_link.
type Link struct {
	ID          string
	PortfolioID string
	Type        string
	Label       string
	URL         string
	SortOrder   int
}

// LinkInput is one link in a create or update request.
type LinkInput struct {
	LinkType  *string `json:"linkType"`
	LinkLabel *string `json:"linkLabel"`
	LinkURL   *string `json:"linkUrl"`
	SortOrder int     `json:"sortOrder"`
}

// Input is the create and update request body. On update a nil field (null or left out) keeps its
// value and a blank optional field ("" or only spaces) is cleared to NULL; on create both mean no
// value. PortfolioName can never be blank. Nil Links keeps the links; an empty list removes them.
type Input struct {
	PortfolioName *string      `json:"portfolioName"`
	Subtitle      *string      `json:"subtitle"`
	Description   *string      `json:"description"`
	TechStack     *string      `json:"techStack"`
	StartDt       *string      `json:"startDt"`
	EndDt         *string      `json:"endDt"`
	ProjectRole   *string      `json:"projectRole"`
	Links         *[]LinkInput `json:"links"`
	UseYn         *string      `json:"useYn"`
}

// LinkResponse matches the Java LinkResponse.
type LinkResponse struct {
	LinkType  string `json:"linkType"`
	LinkLabel string `json:"linkLabel"`
	LinkURL   string `json:"linkUrl"`
	SortOrder int    `json:"sortOrder"`
}

// Response matches the Java PortfolioResponse and PortfolioDetailResponse: the same fields,
// with the creation time already formatted (date only in lists, date and time in detail).
type Response struct {
	ID                string         `json:"id"`
	UserID            string         `json:"userId"`
	PortfolioName     string         `json:"portfolioName"`
	Subtitle          *string        `json:"subtitle"`
	Description       *string        `json:"description"`
	TechStack         *string        `json:"techStack"`
	StartDt           *string        `json:"startDt"`
	EndDt             *string        `json:"endDt"`
	ProjectRole       *string        `json:"projectRole"`
	Links             []LinkResponse `json:"links"`
	UseYn             string         `json:"useYn"`
	FormattedCreateDt string         `json:"formattedCreateDt"`
}

const (
	listDate   = "2006-01-02"
	detailDate = "2006-01-02 15:04:05"
)

func respond(p Portfolio, links []Link, layout string) Response {
	out := make([]LinkResponse, 0, len(links))
	for _, l := range links {
		out = append(out, LinkResponse{LinkType: l.Type, LinkLabel: l.Label, LinkURL: l.URL, SortOrder: l.SortOrder})
	}
	created := ""
	if !p.CreateDt.IsZero() {
		created = p.CreateDt.Format(layout)
	}
	return Response{ID: p.ID, UserID: p.UserID, PortfolioName: p.Name, Subtitle: p.Subtitle, Description: p.Description,
		TechStack: p.TechStack, StartDt: p.StartDt, EndDt: p.EndDt, ProjectRole: p.ProjectRole, Links: out,
		UseYn: p.UseYn, FormattedCreateDt: created}
}
