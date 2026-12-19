package com.myworld.yuunnmy.desktop;

import java.util.ArrayList;
import java.util.List;

/**
 * @작성자 : zemnnni
 * @파일명 : TrialReport
 * @작성일 : 2026-12-19
 * @설명 : 시험 결과. 블록 번호·종류·방법·성공 여부·걸린 시간만 담는다. 블로그 아이디·제목·글 내용·주소는 담지 않는다.
 */
public class TrialReport {

    String appVersion;
    String startedAt;
    String finishedAt;
    String result;
    String error;
    int blockCount;
    List<Pass> passes = new ArrayList<>();

    /**
     * @설명 : 새 글 하나에 초안을 끝까지 넣고 임시저장한 한 회차.
     */
    public static class Pass {
        int pass;
        boolean titleOk;
        long titleMillis;
        List<BlockResult> blocks = new ArrayList<>();
        Boolean orderKept;
        boolean saved;
        long saveMillis;
        boolean stoppedByGuard;
        String error;
        List<String> screenshots = new ArrayList<>();
    }

    /**
     * @설명 : 블록 하나와 그 블록에 써 본 방법들.
     */
    public static class BlockResult {
        int index;
        String type;
        boolean success;
        List<Attempt> attempts = new ArrayList<>();
    }

    /**
     * @설명 : 방법 하나를 써 본 결과. textKept 등은 그 블록 종류에 해당할 때만 채운다.
     */
    public static class Attempt {
        String method;
        String methodLabel;
        boolean inserted;
        boolean success;
        long millis;
        Boolean textKept;
        Boolean lineBreaksKept;
        Boolean typeKept;
        Boolean positionKept;
        Boolean formatKept;
        List<String> formatsMissing;
        String error;
    }
}
