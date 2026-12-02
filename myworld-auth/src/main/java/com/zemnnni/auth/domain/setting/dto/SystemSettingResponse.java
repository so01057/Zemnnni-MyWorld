package com.zemnnni.auth.domain.setting.dto;

import com.zemnnni.auth.domain.setting.entity.SystemSetting;
import lombok.Builder;
import lombok.Getter;

@Getter
@Builder
public class SystemSettingResponse {
    private String key;
    private String value;
    private String description;
    private String modifier;
    private String modifyDt;

    public static SystemSettingResponse of(final SystemSetting setting) {
        return SystemSettingResponse.builder()
                .key(setting.getSettingKey())
                .value(setting.getSettingValue())
                .description(setting.getDescription())
                .modifier(setting.getModifier())
                .modifyDt(setting.getModifyDt() != null ? setting.getModifyDt().toString() : null)
                .build();
    }
}
