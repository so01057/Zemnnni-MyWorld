/**
 * @파일명 : useSendUploads
 * @설명 : 이 리뷰의 사진 줄을 한 장씩 보낸다. 리뷰 화면과 초안 화면이 함께 써서 둘 사이를 옮겨도 올리기가 끊기지 않는다(T-40dr).
 *        두 화면을 모두 떠나면 다음 장부터 멈춘다. 떠나기 전에 묻는 것은 dropUploadsAsk(router.jsx setLeaveGuard)와 useUnloadWarning이다.
 */
import { useEffect, useRef } from 'react';
import { errorText } from '../lib/messages.js';
import { uploads } from '../lib/uploadStore.js';

export function useSendUploads(reviewId, { on, reviews, onUploaded }) {
  const uploaded = useRef(onUploaded);
  uploaded.current = onUploaded;
  useEffect(() => {
    if (!on) return undefined;
    uploads.start(reviewId, {
      upload: (file) => reviews.uploadPhoto(reviewId, file),
      reorder: (photoIds) => reviews.reorderPhotos(reviewId, photoIds),
      onUploaded: (photos) => uploaded.current(photos),
      describe: (e) => errorText(e, 'photo'),
    });
    return () => uploads.stop(reviewId);
  }, [on, reviewId, reviews]);
}

/* 올리는 중이면 떠날 때 물을 것. 떠나면 기다리는 장을 버린다 */
export function dropUploadsAsk(id) {
  if (!uploads.summary(id).active) return null;
  return {
    text: '사진을 올리는 중이에요. 떠나면 아직 올리지 않은 사진은 올리지 않아요. 떠날까요?',
    why: '아직 올리지 않은 사진은 올리지 않아요.',
    leave: () => uploads.dropWaiting(id),
  };
}

/* 새로 고침이나 창 닫기를 브라우저가 묻게 한다 */
export function useUnloadWarning(on) {
  useEffect(() => {
    if (!on) return undefined;
    const onBeforeUnload = (e) => { e.preventDefault(); e.returnValue = ''; };
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => window.removeEventListener('beforeunload', onBeforeUnload);
  }, [on]);
}
