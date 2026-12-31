/**
 * @작성자 : zemnnni
 * @파일명 : Warning
 * @작성일 : 2026-12-31
 * @설명 : 앰버 ! 아이콘이 붙은 안내 줄. id, role, ref 등은 그대로 <p>에 붙는다
 */
import React, { forwardRef } from 'react';

export default forwardRef(function Warning({ children, ...rest }, ref) {
  return (
    <p className="dev-warning" ref={ref} {...rest}>
      <span className="dev-warning-icon" aria-hidden="true">!</span>
      <span>{children}</span>
    </p>
  );
});
