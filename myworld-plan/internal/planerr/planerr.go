// Package planerr holds the plan error codes PLAN001..PLAN044 with the same HTTP status and
// wording as the Java PlanErrorCode and messages.properties; PLAN045 on are Go-only. A code's meaning never changes
// once deployed; add new ones at the end. PLAN014 (event status) and PLAN024 (to-do) left with the
// to-dos and the event status on 2026-12-25; their numbers are not reused.
package planerr

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Code is one PLANxxx code.
type Code string

const (
	CalendarNotFound            Code = "PLAN001"
	CalendarAccessDenied        Code = "PLAN002"
	CalendarOwnerOnly           Code = "PLAN003"
	InviteCodeInvalid           Code = "PLAN004"
	CalendarAlreadyJoined       Code = "PLAN005"
	CalendarMemberNotFound      Code = "PLAN006"
	CalendarOwnerCannotLeave    Code = "PLAN007"
	MemberNicknameTooLong       Code = "PLAN008"
	EventNotFound               Code = "PLAN009"
	RecurrenceRuleNotFound      Code = "PLAN010"
	RecurrenceSeriesNotFound    Code = "PLAN011"
	AssigneeNotMember           Code = "PLAN012"
	RecurrenceEndBeforeStart    Code = "PLAN013"
	EventEndBeforeStart         Code = "PLAN015"
	RecurrenceTypeInvalid       Code = "PLAN016"
	MonthlyModeInvalid          Code = "PLAN017"
	AdjustDirectionRequired     Code = "PLAN018"
	DayOfWeekInvalid            Code = "PLAN019"
	WeekOfMonthInvalid          Code = "PLAN020"
	DayOfWeekRequired           Code = "PLAN021"
	CommentNotFound             Code = "PLAN022"
	CommentAuthorOnly           Code = "PLAN023"
	NotificationNotFound        Code = "PLAN025"
	PeriodDateRequired          Code = "PLAN026"
	PeriodMarkerDuplicated      Code = "PLAN027"
	PeriodMarkerNotFound        Code = "PLAN028"
	PeriodMarkerUpdateOwnerOnly Code = "PLAN029"
	PeriodMarkerDeleteOwnerOnly Code = "PLAN030"
	PeriodMarkerTypeInvalid     Code = "PLAN031"
	ShareCodeRequired           Code = "PLAN032"
	ShareCodeInvalid            Code = "PLAN033"
	ShareCodeOwn                Code = "PLAN034"
	ShareCodeUsed               Code = "PLAN035"
	ShareAlreadyConnected       Code = "PLAN036"
	ShareNotFound               Code = "PLAN037"
	ShareRevokeForbidden        Code = "PLAN038"
	ShareUpdateOwnerOnly        Code = "PLAN039"
	ShareLabelTooLong           Code = "PLAN040"
	CycleLengthOutOfRange       Code = "PLAN041"
	HistoryCycleCountOutOfRange Code = "PLAN042"
	QueryRangeInvalid           Code = "PLAN043"
	QueryRangeTooLong           Code = "PLAN044"
	DayPhotoNotFound            Code = "PLAN045"
	DayPhotoFileRequired        Code = "PLAN046"
	DayPhotoTooLarge            Code = "PLAN047"
	DayPhotoTypeInvalid         Code = "PLAN048"
	DayPhotoUnreadable          Code = "PLAN049"
	DayPhotoTooManyPixels       Code = "PLAN050"
	GifticonNotFound            Code = "PLAN051"
	GifticonTitleTooLong        Code = "PLAN052"
	GifticonLimitReached        Code = "PLAN053"
	DayPhotoDecodeTooLarge      Code = "PLAN054"
	UploadsBusy                 Code = "PLAN055"
	ExtractCalendarRequired     Code = "PLAN056"
	ExtractBusy                 Code = "PLAN057"
	ExtractDailyLimit           Code = "PLAN058"
	ExtractNotFound             Code = "PLAN059"
	ExtractItemNotFound         Code = "PLAN060"
	ExtractTextInvalid          Code = "PLAN061"
	ExtractAudioTypeInvalid     Code = "PLAN062"
	ExtractAudioTooLong         Code = "PLAN063"
	ExtractAudioUnavailable     Code = "PLAN064"
	ExtractNotRetryable         Code = "PLAN065"
	ExtractItemClosed           Code = "PLAN066"
	ExtractAudioTooLarge        Code = "PLAN067"
	ExtractFileRequired         Code = "PLAN068"
	ExtractItemInvalid          Code = "PLAN069"
)

type entry struct {
	status  int
	message string
}

/* messages.properties error.plan.NNN, word for word. {0} {1} are filled by New. */
var table = map[Code]entry{
	CalendarNotFound:            {http.StatusNotFound, "캘린더를 찾을 수 없습니다."},
	CalendarAccessDenied:        {http.StatusForbidden, "해당 캘린더에 대한 접근 권한이 없습니다."},
	CalendarOwnerOnly:           {http.StatusForbidden, "캘린더 소유자만 수행할 수 있는 작업입니다."},
	InviteCodeInvalid:           {http.StatusNotFound, "유효하지 않은 초대 코드입니다."},
	CalendarAlreadyJoined:       {http.StatusConflict, "이미 참여 중인 캘린더입니다."},
	CalendarMemberNotFound:      {http.StatusNotFound, "캘린더 멤버가 아닙니다."},
	CalendarOwnerCannotLeave:    {http.StatusBadRequest, "캘린더 소유자는 나가거나 제외할 수 없습니다. 캘린더 삭제를 이용하세요."},
	MemberNicknameTooLong:       {http.StatusBadRequest, "별명은 50자를 초과할 수 없습니다."},
	EventNotFound:               {http.StatusNotFound, "일정을 찾을 수 없습니다."},
	RecurrenceRuleNotFound:      {http.StatusNotFound, "반복 규칙을 찾을 수 없습니다."},
	RecurrenceSeriesNotFound:    {http.StatusNotFound, "반복 일정을 찾을 수 없습니다."},
	AssigneeNotMember:           {http.StatusBadRequest, "담당자는 해당 캘린더의 멤버여야 합니다."},
	RecurrenceEndBeforeStart:    {http.StatusBadRequest, "반복 종료일은 시작일 이후여야 합니다."},
	EventEndBeforeStart:         {http.StatusBadRequest, "종료 일시는 시작 일시보다 빠를 수 없습니다."},
	RecurrenceTypeInvalid:       {http.StatusBadRequest, "반복 유형이 올바르지 않습니다."},
	MonthlyModeInvalid:          {http.StatusBadRequest, "매월 반복 기준이 올바르지 않습니다."},
	AdjustDirectionRequired:     {http.StatusBadRequest, "주말/공휴일 회피 시 이동 방향을 지정해야 합니다."},
	DayOfWeekInvalid:            {http.StatusBadRequest, "요일 값이 올바르지 않습니다."},
	WeekOfMonthInvalid:          {http.StatusBadRequest, "몇째 주인지 올바르게 지정해야 합니다."},
	DayOfWeekRequired:           {http.StatusBadRequest, "요일을 올바르게 지정해야 합니다."},
	CommentNotFound:             {http.StatusNotFound, "댓글을 찾을 수 없습니다."},
	CommentAuthorOnly:           {http.StatusForbidden, "본인이 작성한 댓글만 삭제할 수 있습니다."},
	NotificationNotFound:        {http.StatusNotFound, "알림을 찾을 수 없습니다."},
	PeriodDateRequired:          {http.StatusBadRequest, "날짜는 필수입니다."},
	PeriodMarkerDuplicated:      {http.StatusConflict, "이미 {0}에 같은 종류({1}) 기록이 있어요."},
	PeriodMarkerNotFound:        {http.StatusNotFound, "기록을 찾을 수 없습니다."},
	PeriodMarkerUpdateOwnerOnly: {http.StatusForbidden, "본인의 기록만 수정할 수 있습니다."},
	PeriodMarkerDeleteOwnerOnly: {http.StatusForbidden, "본인의 기록만 삭제할 수 있습니다."},
	PeriodMarkerTypeInvalid:     {http.StatusBadRequest, "마커 종류는 START 또는 END여야 합니다."},
	ShareCodeRequired:           {http.StatusBadRequest, "코드를 입력해주세요."},
	ShareCodeInvalid:            {http.StatusNotFound, "유효하지 않은 코드입니다."},
	ShareCodeOwn:                {http.StatusBadRequest, "본인이 발급한 코드는 사용할 수 없습니다."},
	ShareCodeUsed:               {http.StatusConflict, "이미 사용된 코드입니다."},
	ShareAlreadyConnected:       {http.StatusConflict, "이미 그 사람과 연결되어 있어요."},
	ShareNotFound:               {http.StatusNotFound, "연결을 찾을 수 없습니다."},
	ShareRevokeForbidden:        {http.StatusForbidden, "본인과 관련된 연결만 해지할 수 있습니다."},
	ShareUpdateOwnerOnly:        {http.StatusForbidden, "본인이 발급한 연결만 수정할 수 있습니다."},
	ShareLabelTooLong:           {http.StatusBadRequest, "표시명은 {0}자를 초과할 수 없습니다."},
	CycleLengthOutOfRange:       {http.StatusBadRequest, "주기 길이는 {0}~{1}일 사이로 입력해주세요."},
	HistoryCycleCountOutOfRange: {http.StatusBadRequest, "평균 계산 주기 개수는 {0}~{1}개 사이로 입력해주세요."},
	QueryRangeInvalid:           {http.StatusBadRequest, "조회 기간이 올바르지 않습니다. 종료일이 시작일보다 앞설 수 없습니다."},
	QueryRangeTooLong:           {http.StatusBadRequest, "조회 기간은 최대 {0}일입니다."},
	DayPhotoNotFound:            {http.StatusNotFound, "사진을 찾을 수 없습니다."},
	DayPhotoFileRequired:        {http.StatusBadRequest, "사진 파일을 file 항목으로 올려주세요."},
	DayPhotoTooLarge:            {http.StatusRequestEntityTooLarge, "사진은 {0}MB까지 올릴 수 있습니다."},
	DayPhotoTypeInvalid:         {http.StatusBadRequest, "JPEG, PNG, WebP 사진만 올릴 수 있습니다."},
	DayPhotoUnreadable:          {http.StatusBadRequest, "사진을 읽을 수 없습니다. 파일이 손상되지 않았는지 확인해주세요."},
	DayPhotoTooManyPixels:       {http.StatusBadRequest, "사진 해상도는 {0}만 화소까지 올릴 수 있습니다."},
	GifticonNotFound:            {http.StatusNotFound, "기프티콘을 찾을 수 없습니다."},
	GifticonTitleTooLong:        {http.StatusBadRequest, "기프티콘 제목은 {0}자를 초과할 수 없습니다."},
	GifticonLimitReached:        {http.StatusConflict, "안 쓴 기프티콘은 캘린더마다 {0}개까지 둘 수 있습니다. 쓴 것은 사용 완료로 표시하거나 지워주세요."},
	DayPhotoDecodeTooLarge:      {http.StatusBadRequest, "이 사진은 여는 데 필요한 용량이 너무 큽니다. 크기를 줄이거나 일반 JPEG로 저장해 다시 올려주세요."},
	UploadsBusy:                 {http.StatusServiceUnavailable, "지금 올리는 사진이 많아요. 잠시 뒤 다시 시도해 주세요."},
	ExtractCalendarRequired:     {http.StatusBadRequest, "일정을 넣을 캘린더를 골라 주세요."},
	ExtractBusy:                 {http.StatusConflict, "지금 일정을 뽑는 중이에요. 끝난 뒤 다시 올려 주세요."},
	ExtractDailyLimit:           {http.StatusTooManyRequests, "일정 뽑기는 하루 {0}번까지 할 수 있어요. 내일 다시 시도해 주세요."},
	ExtractNotFound:             {http.StatusNotFound, "뽑은 일정을 찾을 수 없습니다."},
	ExtractItemNotFound:         {http.StatusNotFound, "일정 후보를 찾을 수 없습니다."},
	ExtractTextInvalid:          {http.StatusBadRequest, "글은 1자부터 {0}자까지 보낼 수 있습니다."},
	ExtractAudioTypeInvalid:     {http.StatusBadRequest, "WebM, Ogg, MP4(M4A), MP3, WAV 음성만 올릴 수 있습니다."},
	ExtractAudioTooLong:         {http.StatusBadRequest, "음성은 {0}분까지 올릴 수 있습니다."},
	ExtractAudioUnavailable:     {http.StatusBadRequest, "지금은 음성으로 일정을 뽑을 수 없습니다."},
	ExtractNotRetryable:         {http.StatusConflict, "다시 시도할 수 없는 뽑기입니다. 새로 올려 주세요."},
	ExtractItemClosed:           {http.StatusConflict, "이미 저장했거나 버린 후보입니다."},
	ExtractAudioTooLarge:        {http.StatusRequestEntityTooLarge, "음성은 {0}MB까지 올릴 수 있습니다."},
	ExtractFileRequired:         {http.StatusBadRequest, "파일을 file 항목으로 올려주세요."},
	ExtractItemInvalid:          {http.StatusBadRequest, "후보의 {0} 값이 올바르지 않습니다."},
}

// New builds the error response for code, filling {0}, {1}, ... with args in order, the way
// Spring's MessageSource did with MessageFormat.
func New(code Code, args ...any) *response.Error {
	e, ok := table[code]
	if !ok {
		panic("planerr: unknown code " + string(code))
	}
	return &response.Error{Status: e.status, Code: string(code), Detail: Format(e.message, args...)}
}

// Format replaces {i} with the i-th argument.
func Format(message string, args ...any) string {
	for i, a := range args {
		message = strings.ReplaceAll(message, "{"+strconv.Itoa(i)+"}", fmt.Sprint(a))
	}
	return message
}

// Codes lists every code, for tests.
func Codes() []Code {
	out := make([]Code, 0, len(table))
	for c := range table {
		out = append(out, c)
	}
	return out
}
