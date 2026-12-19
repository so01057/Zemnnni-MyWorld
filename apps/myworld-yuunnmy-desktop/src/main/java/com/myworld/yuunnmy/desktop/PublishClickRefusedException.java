package com.myworld.yuunnmy.desktop;

/**
 * @작성자 : zemnnni
 * @파일명 : PublishClickRefusedException
 * @작성일 : 2026-12-19
 * @설명 : 발행으로 보이는 대상을 누르려 할 때 던진다. 블록 실패로 삼키지 않고 실행 전체를 멈춘다.
 */
public class PublishClickRefusedException extends RuntimeException {

    public PublishClickRefusedException(String message) {
        super(message);
    }
}
