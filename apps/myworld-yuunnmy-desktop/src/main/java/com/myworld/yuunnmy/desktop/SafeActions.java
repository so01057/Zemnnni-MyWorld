package com.myworld.yuunnmy.desktop;

import com.microsoft.playwright.Frame;
import com.microsoft.playwright.Locator;
import com.microsoft.playwright.Page;

import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/**
 * @작성자 : zemnnni
 * @파일명 : SafeActions
 * @작성일 : 2026-12-19
 * @설명 : 도구의 모든 클릭과 키 입력이 지나는 곳. 누르기 전에 대상(가장 가까운 버튼·링크까지)을 PublishGuard 로 본다.
 */
public final class SafeActions {

    private static final String DESCRIBE_TARGET = """
            el => {
              const pick = (node) => {
                const attrs = {};
                if (!node || !node.attributes) return {text: '', attrs};
                for (const at of node.attributes) attrs[at.name] = at.value;
                const text = [node.innerText || '', node.textContent || '', node.value || ''].join(' ');
                return {text, attrs};
              };
              const self = pick(el);
              const owner = el.closest ? el.closest('button, a, [role=button], input[type=submit], input[type=button]') : null;
              const up = owner && owner !== el ? pick(owner) : {text: '', attrs: {}};
              const attrs = {};
              for (const [k, v] of Object.entries(self.attrs)) attrs[k] = v;
              for (const [k, v] of Object.entries(up.attrs)) attrs['owner.' + k] = v;
              return {text: self.text + ' ' + up.text, attrs};
            }
            """;

    private static final String DESCRIBE_ACTIVE = """
            () => {
              const el = document.activeElement;
              if (!el || el === document.body || el.isContentEditable) return null;
              const owner = el.closest('button, a, [role=button], input[type=submit], input[type=button]');
              if (!owner) return null;
              const attrs = {};
              for (const at of owner.attributes) attrs[at.name] = at.value;
              return {text: [owner.innerText || '', owner.textContent || '', owner.value || ''].join(' '), attrs};
            }
            """;

    private SafeActions() {
    }

    public static void click(Locator target, String purpose) {
        guard(target, purpose);
        target.click();
    }

    public static void guard(Locator target, String purpose) {
        Object described = target.evaluate(DESCRIBE_TARGET);
        checkDescribed(described, purpose);
    }

    /**
     * 키는 포커스 있는 요소로 간다. 포커스가 발행 버튼에 있으면 Enter 가 발행이 되므로 먼저 본다.
     */
    public static void press(Page page, List<Frame> frames, String key) {
        guardFocus(frames, "키 " + key);
        page.keyboard().press(key);
    }

    public static void insertText(Page page, List<Frame> frames, String text) {
        guardFocus(frames, "글자 입력");
        page.keyboard().insertText(text);
    }

    static void guardFocus(List<Frame> frames, String purpose) {
        for (Frame frame : frames) {
            if (frame.isDetached()) {
                continue;
            }
            checkDescribed(frame.evaluate(DESCRIBE_ACTIVE), purpose);
        }
    }

    @SuppressWarnings("unchecked")
    private static void checkDescribed(Object described, String purpose) {
        if (!(described instanceof Map<?, ?> map)) {
            return;
        }
        Object text = map.get("text");
        Map<String, String> attrs = new LinkedHashMap<>();
        Object rawAttrs = map.get("attrs");
        if (rawAttrs instanceof Map<?, ?> attrMap) {
            for (Map.Entry<?, ?> entry : attrMap.entrySet()) {
                attrs.put(String.valueOf(entry.getKey()), String.valueOf(entry.getValue()));
            }
        }
        PublishGuard.check(purpose, text == null ? "" : String.valueOf(text), attrs);
    }
}
