package com.zemnnni.plan.global.exception;

import com.zemnnni.common.exception.ErrorCode;
import org.springframework.http.HttpStatus;

/**
 * @작성자 : zemnnni
 * @파일명 : PlanErrorCode
 * @작성일 : 2026-10-24
 * @설명 : plan(캘린더·일정·생리 주기) 서비스 에러 코드. 문구는 messages.properties의 error.plan.{코드번호}. 한 번 배포한 코드의 의미는 바꾸지 않는다.
 */
public enum PlanErrorCode implements ErrorCode {

    CALENDAR_NOT_FOUND(HttpStatus.NOT_FOUND, "PLAN001"),
    CALENDAR_ACCESS_DENIED(HttpStatus.FORBIDDEN, "PLAN002"),
    CALENDAR_OWNER_ONLY(HttpStatus.FORBIDDEN, "PLAN003"),
    INVITE_CODE_INVALID(HttpStatus.NOT_FOUND, "PLAN004"),
    CALENDAR_ALREADY_JOINED(HttpStatus.CONFLICT, "PLAN005"),
    CALENDAR_MEMBER_NOT_FOUND(HttpStatus.NOT_FOUND, "PLAN006"),
    CALENDAR_OWNER_CANNOT_LEAVE(HttpStatus.BAD_REQUEST, "PLAN007"),
    MEMBER_NICKNAME_TOO_LONG(HttpStatus.BAD_REQUEST, "PLAN008"),
    EVENT_NOT_FOUND(HttpStatus.NOT_FOUND, "PLAN009"),
    RECURRENCE_RULE_NOT_FOUND(HttpStatus.NOT_FOUND, "PLAN010"),
    RECURRENCE_SERIES_NOT_FOUND(HttpStatus.NOT_FOUND, "PLAN011"),
    ASSIGNEE_NOT_MEMBER(HttpStatus.BAD_REQUEST, "PLAN012"),
    RECURRENCE_END_BEFORE_START(HttpStatus.BAD_REQUEST, "PLAN013"),
    EVENT_STATUS_INVALID(HttpStatus.BAD_REQUEST, "PLAN014"),
    EVENT_END_BEFORE_START(HttpStatus.BAD_REQUEST, "PLAN015"),
    RECURRENCE_TYPE_INVALID(HttpStatus.BAD_REQUEST, "PLAN016"),
    MONTHLY_MODE_INVALID(HttpStatus.BAD_REQUEST, "PLAN017"),
    ADJUST_DIRECTION_REQUIRED(HttpStatus.BAD_REQUEST, "PLAN018"),
    DAY_OF_WEEK_INVALID(HttpStatus.BAD_REQUEST, "PLAN019"),
    WEEK_OF_MONTH_INVALID(HttpStatus.BAD_REQUEST, "PLAN020"),
    DAY_OF_WEEK_REQUIRED(HttpStatus.BAD_REQUEST, "PLAN021"),
    COMMENT_NOT_FOUND(HttpStatus.NOT_FOUND, "PLAN022"),
    COMMENT_AUTHOR_ONLY(HttpStatus.FORBIDDEN, "PLAN023"),
    TODO_NOT_FOUND(HttpStatus.NOT_FOUND, "PLAN024"),
    NOTIFICATION_NOT_FOUND(HttpStatus.NOT_FOUND, "PLAN025"),
    PERIOD_DATE_REQUIRED(HttpStatus.BAD_REQUEST, "PLAN026"),
    PERIOD_MARKER_DUPLICATED(HttpStatus.CONFLICT, "PLAN027"),
    PERIOD_MARKER_NOT_FOUND(HttpStatus.NOT_FOUND, "PLAN028"),
    PERIOD_MARKER_UPDATE_OWNER_ONLY(HttpStatus.FORBIDDEN, "PLAN029"),
    PERIOD_MARKER_DELETE_OWNER_ONLY(HttpStatus.FORBIDDEN, "PLAN030"),
    PERIOD_MARKER_TYPE_INVALID(HttpStatus.BAD_REQUEST, "PLAN031"),
    SHARE_CODE_REQUIRED(HttpStatus.BAD_REQUEST, "PLAN032"),
    SHARE_CODE_INVALID(HttpStatus.NOT_FOUND, "PLAN033"),
    SHARE_CODE_OWN(HttpStatus.BAD_REQUEST, "PLAN034"),
    SHARE_CODE_USED(HttpStatus.CONFLICT, "PLAN035"),
    SHARE_ALREADY_CONNECTED(HttpStatus.CONFLICT, "PLAN036"),
    SHARE_NOT_FOUND(HttpStatus.NOT_FOUND, "PLAN037"),
    SHARE_REVOKE_FORBIDDEN(HttpStatus.FORBIDDEN, "PLAN038"),
    SHARE_UPDATE_OWNER_ONLY(HttpStatus.FORBIDDEN, "PLAN039"),
    SHARE_LABEL_TOO_LONG(HttpStatus.BAD_REQUEST, "PLAN040"),
    CYCLE_LENGTH_OUT_OF_RANGE(HttpStatus.BAD_REQUEST, "PLAN041"),
    HISTORY_CYCLE_COUNT_OUT_OF_RANGE(HttpStatus.BAD_REQUEST, "PLAN042"),
    QUERY_RANGE_INVALID(HttpStatus.BAD_REQUEST, "PLAN043"),
    QUERY_RANGE_TOO_LONG(HttpStatus.BAD_REQUEST, "PLAN044");

    private final HttpStatus status;
    private final String code;

    PlanErrorCode(final HttpStatus status, final String code) {
        this.status = status;
        this.code = code;
    }

    @Override
    public HttpStatus getStatus() {
        return status;
    }

    @Override
    public String getCode() {
        return code;
    }

    @Override
    public String getMessageKey() {
        return "error.plan." + code.substring("PLAN".length());
    }
}
