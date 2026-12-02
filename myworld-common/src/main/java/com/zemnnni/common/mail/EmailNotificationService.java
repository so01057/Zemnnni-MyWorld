/**
 * @작성자 : jaemin.shin
 * @파일명 : EmailNotificationService
 * @작성일 : 2026-07-01
 * @설명 : 전사 공통 Gmail SMTP HTML 이메일 발송 서비스
 */
package com.zemnnni.common.mail;

import jakarta.mail.internet.MimeMessage;
import lombok.extern.slf4j.Slf4j;
import org.springframework.mail.javamail.JavaMailSender;
import org.springframework.mail.javamail.MimeMessageHelper;

@Slf4j
public class EmailNotificationService {

    private final JavaMailSender mailSender;
    private final String         senderAddress;

    public EmailNotificationService(JavaMailSender mailSender, String senderAddress) {
        this.mailSender    = mailSender;
        this.senderAddress = senderAddress;
    }

    public void send(String to, String subject, String htmlBody) {
        try {
            MimeMessage message = mailSender.createMimeMessage();
            MimeMessageHelper helper = new MimeMessageHelper(message, true, "UTF-8");
            helper.setFrom(senderAddress);
            helper.setTo(to);
            helper.setSubject(subject);
            helper.setText(htmlBody, true);
            mailSender.send(message);
            log.info("[EmailNotificationService] 이메일 발송 완료 - to: {}, subject: {}", to, subject);
        } catch (Exception e) {
            log.error("[EmailNotificationService] 이메일 발송 실패 - to: {}: {}", to, e.getMessage());
        }
    }
}
