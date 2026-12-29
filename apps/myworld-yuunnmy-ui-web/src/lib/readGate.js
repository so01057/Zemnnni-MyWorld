/**
 * @파일명 : readGate
 * @설명 : 저장과 엇갈린 읽기의 답을 버린다(T-128g). 저장보다 먼저 나갔거나 저장 중에 나간 읽기는 저장 전의 값을 담고 있을 수 있어,
 *        그대로 받으면 방금 저장한 값이 화면에서 옛것으로 돌아간다. 버린 답이 필요했으면(needed) 저장이 끝난 뒤 한 번 다시 읽는다(reread).
 *        초안 요청도 save로 감싸 한 차례로 친다(T-128j, lib/review.js createReviewLoader.startDraft). 시작하기 전에 읽은 draftingYn N이 늦게 와서 Y를 덮지 않는다.
 */
export function createReadGate(reread) {
  let turn = 0; /* 저장을 시작할 때와 끝낼 때 는다 */
  let saving = 0;
  let missed = false;
  let rereadAt = null;
  return {
    /* 답을 돌려준다. 버렸으면 null */
    async read(get, { needed = true } = {}) {
      const mine = turn;
      const during = saving > 0;
      const answer = await get();
      if (!during && mine === turn) return answer;
      if (!needed) return null;
      if (saving > 0) missed = true;
      else if (rereadAt !== turn) {
        rereadAt = turn;
        reread();
      }
      return null;
    },
    async save(send) {
      turn += 1;
      saving += 1;
      try {
        return await send();
      } finally {
        saving -= 1;
        turn += 1;
      }
    },
    /* 저장 중에 버린 답이 있어 지금 다시 읽어야 하는가. 물어본 쪽이 읽는다 */
    takeMissed() {
      const was = missed;
      missed = false;
      if (was) rereadAt = turn;
      return was;
    },
  };
}

/*
 * 사진을 바꾼 요청과 엇갈린 읽기에서 사진 목록만 버린다(T-128i). 읽는 동안 사진, 캡션, 사진 메뉴가 바뀌었으면(changed) 읽은 목록은 바뀌기 전의 것일 수 있다.
 * 나머지 값은 그대로 주고 목록은 다시 읽는다(reread)
 */
export function createPhotoGate(reread) {
  let turn = 0;
  return {
    changed() { turn += 1; },
    async read(get) {
      const mine = turn;
      const answer = await get();
      if (!answer || mine === turn) return answer;
      reread();
      return withoutPhotos(answer);
    },
  };
}

/* 사진 목록을 뺀 답. 받는 쪽은 있던 사진을 남긴다 */
export const withoutPhotos = (review) => review && { ...review, photos: undefined };
