PR #262 접근성 트리 요약 (head a4bf6323ac5dd7f422c9327e64ae906238d0c630 + origin/main 로컬 합침, Chromium CDP Accessibility.getFullAXTree + Playwright ariaSnapshot)

## confirm-clean
- role=dialog name: 이 초안으로 확정할까요?
- description(AX): 1번째 초안으로 확정하면 이 리뷰의 포인트·사진·초안을 더 고칠 수 없어요.
- aria-describedby: :rf: → .modal-body (창 안 true, 같은 id 1개, 이 id를 가리키는 요소 1개)
- getByRole(dialog, {description}) 개수: 1
- 첫 포커스: button:취소, Tab 가둠: true, Esc 닫힘: true, 연 버튼으로 복귀: true, 끊긴 aria-describedby: 0

```
- dialog "이 초안으로 확정할까요?":
  - heading "이 초안으로 확정할까요?" [level=2]
  - paragraph: 1번째 초안으로 확정하면 이 리뷰의 포인트·사진·초안을 더 고칠 수 없어요.
  - status
  - button "취소"
  - button "확정"
```

## confirm-remaining
- role=dialog name: 이 초안으로 확정할까요?
- description(AX): 1번째 초안으로 확정하면 이 리뷰의 포인트·사진·초안을 더 고칠 수 없어요. 남은 문제 4건이 있어요. 읽어 보고 정해 주세요. [2. 근거 없는 사실] 지어낸 남은 지적 본문 분량: 본문이 308자입니다. 글이 길어 마지막 고침이 잘렸어요. 앞 버전을 남겼어요. 고치기 전 지적: [3. 문체] 지어낸 생성 때 지적
- aria-describedby: :rf: → .modal-body (창 안 true, 같은 id 1개, 이 id를 가리키는 요소 1개)
- getByRole(dialog, {description}) 개수: 1
- 첫 포커스: button:취소, Tab 가둠: true, Esc 닫힘: true, 연 버튼으로 복귀: true, 끊긴 aria-describedby: 0

```
- dialog "이 초안으로 확정할까요?":
  - heading "이 초안으로 확정할까요?" [level=2]
  - paragraph: 1번째 초안으로 확정하면 이 리뷰의 포인트·사진·초안을 더 고칠 수 없어요.
  - paragraph: 남은 문제 4건이 있어요. 읽어 보고 정해 주세요.
  - list:
    - listitem: "[2. 근거 없는 사실] 지어낸 남은 지적"
    - listitem: "본문 분량: 본문이 308자입니다."
    - listitem: 글이 길어 마지막 고침이 잘렸어요. 앞 버전을 남겼어요.
    - listitem: "고치기 전 지적: [3. 문체] 지어낸 생성 때 지적"
  - status
  - button "취소"
  - button "그래도 확정"
```

## photo-delete
- role=dialog name: 사진 지우기
- description(AX): 1번째 사진(01_v262-a.png)을 지울까요? 뒤 사진이 한 칸씩 당겨지고, 초안의 사진 블록 이름도 바뀌어요.
- aria-describedby: :rb: → .modal-body (창 안 true, 같은 id 1개, 이 id를 가리키는 요소 1개)
- getByRole(dialog, {description}) 개수: 1
- 첫 포커스: button:취소, Tab 가둠: true, Esc 닫힘: true, 연 버튼으로 복귀: true, 끊긴 aria-describedby: 0

```
- dialog "사진 지우기":
  - heading "사진 지우기" [level=2]
  - paragraph: 1번째 사진(01_v262-a.png)을 지울까요? 뒤 사진이 한 칸씩 당겨지고, 초안의 사진 블록 이름도 바뀌어요.
  - status
  - button "취소"
  - button "지우기"
```

## admin-approve
- role=dialog name: 신청 승인
- description(AX): 이 사용자를 정회원으로 등록할까요? 바로 리뷰 노트를 쓸 수 있게 돼요. 사용자 ID 01madcvaw964mqa9pw6r2kvwjg 한 줄 관리자 창 확인용 지어낸 신청
- aria-describedby: :r5: → .modal-body (창 안 true, 같은 id 1개, 이 id를 가리키는 요소 1개)
- getByRole(dialog, {description}) 개수: 1
- 첫 포커스: button:닫기, Tab 가둠: true, Esc 닫힘: true, 연 버튼으로 복귀: true, 끊긴 aria-describedby: 0

```
- dialog "신청 승인":
  - heading "신청 승인" [level=2]
  - paragraph: 이 사용자를 정회원으로 등록할까요? 바로 리뷰 노트를 쓸 수 있게 돼요.
  - term: 사용자 ID
  - definition: 01madcvaw964mqa9pw6r2kvwjg
  - term: 한 줄
  - definition: 관리자 창 확인용 지어낸 신청
  - status
  - button "닫기"
  - button "승인"
```

## admin-concept-archive
- role=dialog name: 컨셉 보관
- description(AX): 털털한을(를) 보관할까요? 리뷰 화면에서 더 고를 수 없어요. 이미 이 컨셉을 고른 리뷰의 다음 초안은 맨 앞 컨셉으로 써요.
- aria-describedby: :r5: → .modal-body (창 안 true, 같은 id 1개, 이 id를 가리키는 요소 1개)
- getByRole(dialog, {description}) 개수: 1
- 첫 포커스: button:닫기, Tab 가둠: true, Esc 닫힘: true, 연 버튼으로 복귀: true, 끊긴 aria-describedby: 0

```
- dialog "컨셉 보관":
  - heading "컨셉 보관" [level=2]
  - paragraph: 털털한을(를) 보관할까요? 리뷰 화면에서 더 고를 수 없어요. 이미 이 컨셉을 고른 리뷰의 다음 초안은 맨 앞 컨셉으로 써요.
  - status
  - button "닫기"
  - button "보관"
```

## admin-guide-approve
- role=dialog name: 가이드 승인
- description(AX): 3번째 버전을 승인할까요? 다음 초안부터 이 가이드로 써요. 지금 쓰는 2번째 버전은 지난 승인이 되고, 나중에 다시 승인할 수 있어요.
- aria-describedby: :r5: → .modal-body (창 안 true, 같은 id 1개, 이 id를 가리키는 요소 1개)
- getByRole(dialog, {description}) 개수: 1
- 첫 포커스: button:닫기, Tab 가둠: true, Esc 닫힘: true, 연 버튼으로 복귀: true, 끊긴 aria-describedby: 0

```
- dialog "가이드 승인":
  - heading "가이드 승인" [level=2]
  - paragraph: 3번째 버전을 승인할까요? 다음 초안부터 이 가이드로 써요.
  - paragraph: 지금 쓰는 2번째 버전은 지난 승인이 되고, 나중에 다시 승인할 수 있어요.
  - status
  - button "닫기"
  - button "승인"
```

## admin-collect
- role=dialog name: 글 수집
- description(AX): 블로그 공개 글을 수집할까요? 이미 받은 글은 건너뛰고 새 글만 받아요.
- aria-describedby: :r9: → .modal-body (창 안 true, 같은 id 1개, 이 id를 가리키는 요소 1개)
- getByRole(dialog, {description}) 개수: 1
- 첫 포커스: button:닫기, Tab 가둠: true, Esc 닫힘: true, 연 버튼으로 복귀: true, 끊긴 aria-describedby: 0

```
- dialog "글 수집":
  - heading "글 수집" [level=2]
  - paragraph: 블로그 공개 글을 수집할까요? 이미 받은 글은 건너뛰고 새 글만 받아요.
  - status
  - button "닫기"
  - button "수집 실행"
```

## plan-modal
- role=dialog name: 캘린더 추가
- description(AX): (없음)
- aria-describedby: (속성 없음)
- getByRole(dialog, {description}) 개수: -
- 첫 포커스: input:, Tab 가둠: true, Esc 닫힘: true, 연 버튼으로 복귀: true, 끊긴 aria-describedby: 0

```
- dialog "캘린더 추가":
  - heading "캘린더 추가" [level=2]
  - button "닫기": ✕
  - button "새로 만들기"
  - button "초대 코드로 참여"
  - text: 캘린더 이름
  - 'textbox "예: 우리 가족, 팀 프로젝트"'
  - text: 색상
  - button "취소"
  - button "생성" [disabled]
  - status
```

