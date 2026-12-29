/**
 * @작성자 : zemnnni
 * @파일명 : unansweredSaves
 * @작성일 : 2026-12-30
 * @설명 : 고치기 요청 가운데 답을 듣지 못한 것을 기억한다. 답이 끊겨도 서버는 저장했을 수 있어, 그 요청에 실은 칸은
 *        서버 값을 모른다. 다음 고치기는 이 칸을 창을 열 때와 같아도 보낸다(docs/reference/services/portfolio.md).
 */

/* 서버가 저장하지 않았다고 답한 것(4xx). 끊김(status 없음)과 5xx는 저장했는지 모른다 */
const refused = (err) => err?.status >= 400 && err.status < 500;

export function createUnansweredSaves() {
  let saves = [];
  return {
    /* 보내기 직전에 부른다. 답이 오기 전에도 모르는 칸이다 */
    begin(id, body) {
      const save = { id, fields: Object.keys(body), lost: false };
      saves.push(save);
      return save;
    },
    /* 저장됐으면 이 요청과 그 앞 요청에서, 이 요청이 실은 칸을 지운다 */
    succeeded(save) {
      const sent = save.fields;
      saves.slice(0, saves.indexOf(save) + 1)
        .filter((s) => s.id === save.id)
        .forEach((s) => { s.fields = s.fields.filter((field) => !sent.includes(field)); });
      saves = saves.filter((s) => s.fields.length > 0);
    },
    failed(save, err) {
      if (refused(err)) saves = saves.filter((s) => s !== save);
      else save.lost = true;
    },
    /* 목록을 읽기 직전에 부르고, 다 읽으면 돌려받은 함수를 부른다. 읽는 사이에 끊긴 저장과, 옛 값으로 열려 있는 창(openId)의 것은 남긴다 */
    beginRead() {
      const known = saves.filter((s) => s.lost);
      return (openId) => { saves = saves.filter((s) => s.id === openId || !known.includes(s)); };
    },
    fieldsOf: (id) => new Set(saves.filter((s) => s.id === id).flatMap((s) => s.fields)),
  };
}
