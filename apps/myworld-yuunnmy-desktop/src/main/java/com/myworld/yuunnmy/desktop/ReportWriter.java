package com.myworld.yuunnmy.desktop;

import com.google.gson.GsonBuilder;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;

/**
 * @작성자 : zemnnni
 * @파일명 : ReportWriter
 * @작성일 : 2026-12-19
 * @설명 : 보고서를 report.json 과 사람이 읽는 report.txt 로 쓴다.
 */
public final class ReportWriter {

    private ReportWriter() {
    }

    public static void write(TrialReport report, Path dir) throws IOException {
        Files.createDirectories(dir);
        String json = new GsonBuilder().setPrettyPrinting().disableHtmlEscaping().serializeNulls().create().toJson(report);
        Files.writeString(dir.resolve("report.json"), json, StandardCharsets.UTF_8);
        Files.writeString(dir.resolve("report.txt"), text(report), StandardCharsets.UTF_8);
    }

    static String text(TrialReport report) {
        StringBuilder sb = new StringBuilder();
        sb.append("네이버 에디터 붙여넣기 시험 보고서\n");
        sb.append("앱 버전: ").append(report.appVersion).append('\n');
        sb.append("시작: ").append(report.startedAt).append(" / 끝: ").append(report.finishedAt).append('\n');
        sb.append("결과: ").append(report.result).append('\n');
        if (report.error != null) {
            sb.append(TrialRunner.RESULT_STOPPED.equals(report.result) ? "멈춘 이유: " : "오류: ").append(report.error).append('\n');
        }
        sb.append("블록 수: ").append(report.blockCount).append("\n\n");
        for (TrialReport.Pass pass : report.passes) {
            sb.append("== 회차 ").append(pass.pass).append(" ==\n");
            sb.append("제목(키 입력): ").append(mark(pass.titleOk)).append(" ").append(pass.titleMillis).append("ms\n");
            for (TrialReport.BlockResult block : pass.blocks) {
                sb.append(String.format("블록 %2d %-8s %s%n", block.index, block.type, mark(block.success)));
                for (TrialReport.Attempt a : block.attempts) {
                    sb.append(String.format("    - %s: %s %dms", a.methodLabel, mark(a.success), a.millis));
                    appendCheck(sb, "글", a.textKept);
                    appendCheck(sb, "줄바꿈", a.lineBreaksKept);
                    appendCheck(sb, "종류", a.typeKept);
                    appendCheck(sb, "위치", a.positionKept);
                    appendCheck(sb, "서식", a.formatKept);
                    if (a.formatsMissing != null) {
                        sb.append(" (빠진 서식 ").append(String.join(",", a.formatsMissing)).append(')');
                    }
                    if (!a.inserted) {
                        sb.append(" [아무것도 안 들어감]");
                    }
                    if (a.error != null) {
                        sb.append(" 오류: ").append(a.error);
                    }
                    sb.append('\n');
                }
            }
            sb.append("전체 순서 유지: ").append(pass.orderKept == null ? "-" : mark(pass.orderKept)).append('\n');
            sb.append("임시저장: ").append(mark(pass.saved)).append(" ").append(pass.saveMillis).append("ms\n");
            if (pass.stoppedByGuard) {
                sb.append("이 회차는 발행 안전장치로 멈춤. 위 블록 결과는 멈추기 전까지다.\n");
            }
            if (pass.error != null) {
                sb.append("회차 오류: ").append(pass.error).append('\n');
            }
            for (String shot : pass.screenshots) {
                sb.append("화면 캡처: ").append(shot).append('\n');
            }
            sb.append('\n');
        }
        return sb.toString();
    }

    private static void appendCheck(StringBuilder sb, String name, Boolean value) {
        if (value != null) {
            sb.append(' ').append(name).append(value ? "○" : "×");
        }
    }

    private static String mark(boolean ok) {
        return ok ? "성공" : "실패";
    }
}
