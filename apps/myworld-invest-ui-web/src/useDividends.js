/**
 * @작성자 : zemnnni
 * @파일명 : useDividends
 * @작성일 : 2026-12-27
 * @설명 : 배당 계산기에 직접 넣은 값의 상태. 저장소(내 자리)가 기준이고 화면은 그것을 비춘다.
 *        - 고칠 때는 내 자리를 다시 읽어 고친 칸만 합친다(userPrefs.saveDividendEdits). 화면이 모르는 줄을 지우지 않는다.
 *        - 옛 값은 이 화면이 옮길 수도, 다른 탭이나 앞서 정리된 effect가 옮길 수도 있다. 누가 옮겼든 내 자리를 다시 읽어 보인다.
 *        - 저장소에 쓰지 못한 칸은 이 화면이 들고 있다가 다음에 고칠 때 함께 쓴다.
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import { claimOwnDividends, loadDividends, mergeDividendEdits, saveDividendEdits } from './userPrefs.js';

/*
 * dividendKey는 내 자리의 키(사용자를 모르면 null), ownKeys는 { owner, ids }로 owner의 키 목록을 받은 뒤에만 dividendKey와 같다.
 * [값, (줄, 칸, 새 값) => 고치기]를 돌려준다
 */
export function useDividends(dividendKey, ownKeys, listManualHoldings) {
    const [state, setState] = useState(() => ({ key: dividendKey, rows: loadDividends(dividendKey) }));
    /* 저장소에 쓰지 못한 칸 { key, edits: { 줄: { 칸: 값 } } } */
    const unsaved = useRef({ key: dividendKey, edits: {} });
    /* 사용자가 바뀌면 effect보다 먼저(그리는 중에) 그 사람의 값으로 바꾼다 */
    if (state.key !== dividendKey) setState({ key: dividendKey, rows: loadDividends(dividendKey) });

    const unsavedOf = (key) => (unsaved.current.key === key ? unsaved.current.edits : {});

    /* 내 자리를 다시 읽어 화면에 넣는다. claimed는 옮긴 결과로, 내 자리에 쓰지 못했을 때도 화면에는 보이게 한다 */
    const show = useCallback((key, claimed) => {
        const stored = loadDividends(key);
        setState((shown) => {
            if (shown.key !== key) return shown;
            const rows = mergeDividendEdits({ ...shown.rows, ...claimed, ...stored }, unsavedOf(key));
            return JSON.stringify(rows) === JSON.stringify(shown.rows) ? shown : { key, rows };
        });
    }, []);

    /* 다른 탭이 내 자리를 바꾸면 따라간다. 처음 읽은 뒤 듣기 시작할 때까지 바뀐 것도 여기서 읽는다 */
    useEffect(() => {
        if (!dividendKey) return undefined;
        show(dividendKey);
        const onStorage = (e) => { if (e.key === dividendKey) show(dividendKey); };
        window.addEventListener('storage', onStorage);
        return () => window.removeEventListener('storage', onStorage);
    }, [dividendKey, show]);

    /* 옛 값 옮기기. 이 effect가 정리돼도 옮기기는 끝까지 가므로 결과를 버리지 않는다. 사용자가 바뀌었으면 show가 거른다.
       직접 입력 종목을 읽지 못하면 옛 값은 그대로 있고 다음에 다시 한다 */
    useEffect(() => {
        if (!dividendKey || ownKeys.owner !== dividendKey) return;
        claimOwnDividends(dividendKey, ownKeys.ids, listManualHoldings)
            .catch(() => null)
            .then((claimed) => show(dividendKey, claimed));
    }, [dividendKey, ownKeys, listManualHoldings, show]);

    const change = (row, field, value) => {
        const before = unsavedOf(dividendKey);
        const edits = { ...before, [row]: { ...before[row], [field]: value } };
        const { rows, saved } = saveDividendEdits(dividendKey, state.rows, edits);
        unsaved.current = { key: dividendKey, edits: saved ? {} : edits };
        setState({ key: dividendKey, rows });
    };

    return [state.rows, change];
}
