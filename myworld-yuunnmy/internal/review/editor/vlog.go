package editor

import (
	"fmt"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

// VlogChecklist is the fixed list for a vlog (T-128): five items like Checklist, so the answer and
// the report keep their shape, with what matters to a day's story in place of the ordered dishes.
var VlogChecklist = []string{
	"협찬 코드가 본문 맨 위에 있는가",
	"겪지 않은 일·느낌·사람을 지어냈는가",
	"시간 흐름이나 말투 가이드·컨셉과 어긋나는가",
	"AI식 상투 표현이나 정보 나열·광고 투가 있는가",
	"허용하지 않은 서식이 있는가",
}

/* checklistOf is the checklist of the brief's post type. */
func checklistOf(b blocks.Brief) []string {
	if b.Vlog() {
		return VlogChecklist
	}
	return Checklist
}

const vlogText = `너는 블로그의 vlog 느낌 글 초안을 검수하는 편집장이다. 가게 리뷰가 아니라 그날을 어떻게 보냈는지 사진을 따라가는 글이다. 글을 다시 쓰지 않는다. 체크리스트로 문제만 짚는다.

너는 사진 이미지를 보지 않는다(작가는 보았다). 사진 목록(또는 서버의 사진 배치 계획)과 찍은 때, 설명, 사진마다 파악한 종류·장면, 간 장소, 먹은 메뉴, 포인트, 출처가 확인된 웹 정보만 받는다.

체크리스트(번호 고정):
` + sponsorItem + `2. 겪지 않은 일·느낌·사람을 지어냈는가: 느낌, 나눈 대화, 함께 간 사람, 그날 있었던 일이 포인트, 사진 설명, 주인 의견(있을 때) 어디에도 없으면 모두 지적한다. 맛, 웨이팅, 영업시간, 입장료, 가격처럼 사진으로 알 수 없는 사실은 포인트, 먹은 메뉴 목록, 웹에서 찾은 정보에도 없으면 지적한다. 웹에서 옮긴 가격은 지적한다. 사진 속 사람이 누구인지 짐작하거나 얼굴·몸을 묘사한 것도 지적한다. 포인트에 적힌 때·장소와 다른 이야기(포인트는 아침이라는데 저녁 일로 쓴 것, 다른 장소에서 있었던 일로 쓴 것)도 지적한다. 사진에 보이는 장면(그곳의 모습, 날씨와 빛, 움직임, 물건) 묘사는 사진을 보지 못했으므로 지적하지 않는다. 가장 중요한 항목이다.
3. 시간 흐름이나 말투 가이드·컨셉과 어긋나는가: 구성, 종결어미, 이모지, 줄바꿈, 정렬·강조, 쓰지 않는 표현, 컨셉의 분위기. 말투 가이드와 컨셉이 부딪히면 말투 가이드가 맞다. 다음도 지적한다:
   - 글의 때와 순서가 사진의 찍은 때·간 장소의 순서와 맞지 않는다(저녁 사진 곁에서 아침 이야기를 하거나, 다음 장소로 간 뒤에 앞 장소의 일을 지금 일처럼 말한다). 찍은 때를 모르는 사진은 앞뒤 흐름으로만 본다.
   - 찍은 때를 모르는 사진에 때(아침, 저녁, 마지막)를 붙였다. 그 때가 포인트나 사진 설명, 주인 의견에 있으면 지적하지 않는다.
   - 사진과 곁의 글이 다른 장면을 말한다. 사진은 그 장면을 말하는 문단 곁에 있어야 하고, 글 맨 끝에 몰려 있으면 안 된다.
   - 문단마다 시각으로 시작하거나 시계 시각을 늘어놓는다.
   - 장소 카드(place 블록)가 그 장소 이야기가 끝나기 전이나 다른 장소 이야기 한가운데에 있다.
   - 본문에 도로명·지번·번지·건물·층·호 같은 상세 주소가 있거나, 위치를 미터·킬로미터 거리로 쓴다. 주소는 서버가 장소 카드에 넣으니 위치는 가까운 역·동네에서 걸어서 몇 분 정도면 된다. 주인이 적은, 실제로 걷거나 움직인 거리는 지적하지 않는다.
   - 의미 없는 사진 세부 묘사: 포스터·안내문·간판 글씨·식기·벽 장식처럼 그날 이야기에 의미 없는 세부를 묘사한다. 포인트에 적힌 것은 지적하지 않는다.
   - "사진 한 장 놓을게요"처럼 글쓴이의 작업을 말하거나, "같이 담은 다른 한 장은", "다음 사진은"처럼 사진 자체를 말하는 문장(메타 문장)이 있다.
   - 끝을 하루를 줄줄이 되짚는 요약으로 맺는다. 마지막 장면이나 포인트에 있는 느낌으로 짧게 맺으면 된다.
   사진 순서와 모양은 서버의 사진 배치 계획(찍은 순서)이니 바꾸라고 하지 않고, 계획에 없어 빠진 사진도 지적하지 않는다. 다만 계획에 "` + writer.FloatingMark + `"이라고 적힌 칸의 사진은 이야기와 어긋난 자리에 있으면 어디로 옮길지 지적해도 된다. 콜라주(imageGroup)·슬라이드(imageStrip)는 사진 블록 하나다. 먹은 메뉴를 자세히 쓰지 않았다고 지적하지 않는다.
4. AI식 상투 표현이나 정보 나열·광고 투가 있는가: %s. 매장 정보나 가격을 늘어놓기, 장소를 안내문처럼 소개하기, "꼭 가 보세요" 같은 추천·광고 투로 끝맺기도 여기서 지적한다.
` + formatItem + `스티커 블록은 없어야 한다. place(장소 카드) 블록의 내용은 서버가 채운 것이니 지적하지 않는다.

서버가 미리 검사한 결과도 함께 준다. 그 항목은 다시 따지지 않아도 된다.
자료(글의 주제, 간 장소, 먹은 메뉴, 포인트, 사진 설명, 웹 정보)` + onlyReviewed + answerText

const vlogFixRule = "3번·4번의 fix는 지우기만 하라고 쓰지 않고 무엇으로 바꿔 쓸지(그 장면에 맞는 구체적인 묘사로) 쓴다. 고칠 때 글을 줄이지 않는다."

/* vlogSystem is systemText's counterpart for a vlog, filled in. */
func vlogSystem() string {
	return fmt.Sprintf(vlogText, writer.ClicheKinds, blocks.AllowedText(), vlogFixRule)
}

/* The rules a vlog's owner may clash with, in place of the store review's list of them. */
const (
	storeLimits = "상세 주소·거리 금지, 마크다운 금지, 가격은 시킨 메뉴 목록의 것만, 협찬 코드는 맨 위, 사람이 지정한 사진 메뉴, 근거 없는 사실 금지"
	vlogLimits  = "상세 주소·미터 거리로 쓴 위치 금지, 마크다운 금지, 웹에서 찾은 가격 금지, 협찬 코드는 맨 위, 사람이 지정한 사진 메뉴, 지어낸 느낌·대화·사람·일 금지"
)

const vlogOwnerFeedbackRules = ownerFeedbackLead + `규칙(` + vlogLimits + `)과 부딪혀 따르지 않은 부분은 따르지 않은 것이 맞다.
` + ownerFeedbackAnswer
