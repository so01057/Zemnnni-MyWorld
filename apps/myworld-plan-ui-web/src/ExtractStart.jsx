/**
 * @작성자 : zemnnni
 * @파일명 : ExtractStart
 * @작성일 : 2026-12-30
 * @설명 : 일정을 뽑을 자료를 고르는 첫 화면(사진, 음성, 글)과 녹음 화면. 꺼진 길은 보이지 않는다.
 */
import AlbumWarning from './AlbumWarning.jsx';
import { AUDIO_ACCEPT } from './extraction.js';
import { PHOTO_ACCEPT } from './dayPhotos.js';
import { timeText } from './recorder.js';

/* 파일 고르기. 칸은 숨기고 글자 단추(label)만 보이며, 포커스와 키보드는 칸이 받는다. 같은 파일을 다시 골라도 알도록 값을 비운다 */
export function FilePick({ accept, label, className = 'btn-secondary', onPick }) {
  const pick = (e) => {
    const [file] = e.target.files;
    e.target.value = '';
    if (file) onPick(file);
  };
  return <label className={`${className} extract-file`}><input type="file" accept={accept} className="plan-sr-only" onChange={pick} />{label}</label>;
}

/*
 * access       { image, audio, text }
 * recorder     useRecorder의 결과. 녹음할 수 없으면 까닭을 보이고 녹음 단추를 뺀다
 * onFile(kind, file), onRecord(), onText()
 */
export function ExtractStart({ access, recorder, onFile, onRecord, onText }) {
  const noMic = recorder.status === 'blocked';
  return (
    <ul className="extract-ways">
      {access.image && (
        <li>
          <h3>사진</h3>
          <p className="extract-hint">초대장, 안내문, 예약 화면처럼 날짜가 적힌 사진 한 장</p>
          <div className="extract-way-actions"><FilePick accept={PHOTO_ACCEPT} label="사진 고르기" onPick={(file) => onFile('image', file)} /></div>
        </li>
      )}
      {access.audio && (
        <li>
          <h3>음성</h3>
          <p className="extract-hint">3분, 10MB까지</p>
          {noMic && (
            <div className="extract-unread extract-no-mic">
              <AlbumWarning>{recorder.reason}</AlbumWarning>
              {recorder.canCheck && <button type="button" className="btn-secondary" aria-disabled={recorder.checking} onClick={recorder.checking ? undefined : recorder.check}>다시 확인</button>}
            </div>
          )}
          <div className="extract-way-actions">
            {!noMic && <button type="button" className="btn-secondary" onClick={onRecord}>녹음하기</button>}
            <FilePick accept={AUDIO_ACCEPT} label="음성 파일 고르기" onPick={(file) => onFile('audio', file)} />
          </div>
        </li>
      )}
      {access.text && (
        <li>
          <h3>글</h3>
          <p className="extract-hint">받은 메시지나 메일을 그대로 붙여 넣어요</p>
          <div className="extract-way-actions"><button type="button" className="btn-secondary" onClick={onText}>글 붙여 넣기</button></div>
        </li>
      )}
    </ul>
  );
}

/* recorder는 useRecorder의 결과. children은 녹음한 것을 들어 보는 칸이다 */
export function ExtractRecord({ recorder, onBack, onSend, children }) {
  const { status, left } = recorder;
  const done = status === 'done';
  return (
    <>
      <p className="extract-status" role="status">{done ? '녹음을 마쳤어요' : status === 'recording' ? '녹음하고 있어요' : '마이크를 켜는 중이에요. 브라우저가 물으면 허용해 주세요.'}</p>
      {status === 'recording' && <p className="extract-time">남은 시간 <span role="timer">{timeText(left)}</span></p>}
      {children}
      <p className="extract-hint">보내기를 누르기 전에는 아무것도 올라가지 않아요. 음성은 글로 바꾼 뒤 그 글만 Claude로 보내져요.</p>
      <div className="extract-actions">
        <button type="button" className="btn-secondary" onClick={onBack}>뒤로</button>
        {status === 'recording' && <button type="button" className="btn-primary" onClick={recorder.stop}>멈추기</button>}
        {done && <button type="button" className="btn-secondary" onClick={recorder.start}>다시 녹음</button>}
        {done && <button type="button" className="btn-primary" onClick={onSend}>보내기</button>}
      </div>
    </>
  );
}
