export function dialogAriaProps(titleId, describedBy) {
  const props = { 'aria-labelledby': titleId };
  if (describedBy) props['aria-describedby'] = describedBy;
  return props;
}
