# AXM listmonk 포크 운영 규칙

이 저장소는 [knadh/listmonk](https://github.com/knadh/listmonk)의 공개 수정판이다.
기반: **v6.2.0** (`ef0a75872463f10a4848af6c547d1c057405453a`).
2026-11-12 수정: 프론트 포함 이미지 빌드, AGPL 소스 링크, 계정 발신자·인증된 Reply-To, CSV 열 맞춤, 캠페인 에디터 개인화, 캠페인 사업자정보 자동 푸터, 비주얼 캠페인 자동 추적, 공개 콘텐츠 AI 크롤러 차단, 포크 운영 문서.
원저작자의 저작권 고지와 [AGPL-3.0 라이선스](LICENSE)를 유지한다.
동적 리스트(LST-4), CSV 열 맞춤, 개인화, 사업자정보 푸터, 인증된 답장 주소, 구독자 목록의 추가 정보 열(LST-15), 표준 추가 정보 사전(LST-18)은 아래 범위로 구현했다.

## 브랜치와 upstream 추종

- `master`: upstream 거울. 직접 커밋하거나 배포하지 않는다.
- `axm/v6.2`: v6.2.0 기반 유지 브랜치이자 GitHub 기본 브랜치. 기능 브랜치를 여기서 만들고 PR로 돌려보낸다. 직접 푸시 대신 PR을 사용한다.
- 공유 유지 브랜치는 force-push하지 않는다. 게시한 태그는 수정하거나 삭제하지 않는다. 유지 브랜치에 PR 검사와 브랜치 보호 설정을 권고한다.
- **knadh/listmonk에 푸시·PR·이슈·댓글을 보내지 않는다.** upstream 기여는 별도 결정한다. `gh`가 부모 저장소를 선택할 수 있으므로 PR 생성은 항상 대상을 명시한다.

```sh
git remote -v
git remote get-url --push upstream # 반드시 no_push
# 새 clone에서는 upstream을 등록한 뒤 푸시를 막는다.
git remote add upstream https://github.com/knadh/listmonk.git
git remote set-url --push upstream no_push
gh repo set-default aegislab-dev/listmonk
gh pr create --repo aegislab-dev/listmonk --base axm/v6.2 --head <feature-branch>
```

`upstream`이 이미 있으면 `remote add`는 생략한다. `master`의 동기화는 다음처럼 fast-forward만 허용한다. 강제 푸시하지 않는다.

```sh
git fetch upstream --tags
git push origin upstream/master:master
```

`axm/v6.2`에서는 GitHub의 **Sync fork** 버튼을 누르지 않는다. upstream master의 v7 개발 코드를 섞게 된다.
upstream 태그도 `axm/v6.2`에 merge하지 않는다. 보안 패치만 하는 기준은 아래 「보안 패치만」절이다.

## 보안 패치만 (LST-87)

2026-11-29 이강주 결정: 이 포크는 [knadh/listmonk](https://github.com/knadh/listmonk) upstream을 따라가지 않는다. v7을 포함한 업스트림 병합·동기화·버전 업데이트를 하지 않는다. 기반은 v6.2.0 포크(`axm/v6.2`)로 두고, 고치는 것은 보안 패치뿐이다. `axm/v6.3`·`axm/v7` 같은 추종 브랜치를 만들지 않는다.

### 보안 경고를 보는 주기와 방법

- 주기: 매월 한 번, 그리고 운영 이미지를 게시하기 전. 그 작업을 맡은 사람이 본다. 경고를 닫는 사람(GitHub dismiss)은 이강주만 한다.
- 보는 곳: GitHub Security의 Dependabot. 목록은 `gh api --paginate "/repos/aegislab-dev/listmonk/dependabot/alerts?state=open&per_page=100"` 로 뽑는다.
- 경고는 고쳤다는 이유로 저장소에서 dismiss하지 않는다. 이번에 올리지 않는 사유는 그 작업의 보고서에 적고, 닫을지는 이강주가 정한다.
- Dependabot이 연 보안 업데이트 PR도 그대로 머지하지 않는다. 아래 기준으로 같은 메이저 안의 패치인지, 우리 쓰임에 닿는지 본 뒤에 고른다.

2026-11-29 저장소 설정: 취약점 알림은 켜져 있다. 보안 업데이트(취약한 의존성만 PR로 여는 automated security fixes)는 꺼져 있다(`enabled: false`). `dependabot.yml`이 없어 버전 업데이트 PR은 만들어지지 않는다. 버전 업데이트는 계속 끄고, 보안 업데이트만 켜는 변경은 이강주 확인 뒤에만 한다.

확인 후 바꿀 내용(지금은 적용하지 않음):

- GitHub → Settings → Code security → Dependabot → Dependabot security updates 를 Enable.
- 같은 상태의 API: `gh api -X PUT /repos/aegislab-dev/listmonk/automated-security-fixes`.
- Dependabot version updates는 켜지 않는다. `dependabot.yml`을 추가하지 않는다.

### 방침 예외: TinyMCE 5→7 (LST-104)

2026-12-04 이강주 결정: 보안 경고 #75(GHSA-q742-qvgc-gc2f, `data-mce-*` 속성을 통한 저장 XSS)를 고치려고 TinyMCE를 5.10.9에서 7.9.3으로 올린다. 메이저를 올리지 않는 위의 기준을 이 한 건에 한해 깬다. 근거는 LST-102 조사 보고서다. 5.x에는 고친 판이 없다(공개 npm의 5.10.9가 마지막 5.x). 위협 모델은 팀원이 쓴 캠페인 본문이 운영자의 편집기에서 실행되는 것이다.

- 올린 것은 `tinymce` 한 줄(`^7.9.3`)이다. 다른 의존성은 올리지 않았고 `@tinymce/tinymce-vue`는 Vue 2용 마지막 판 3.x 그대로다.
- 라이선스: TinyMCE 7은 GPL-2.0-or-later다. 편집기는 `license_key: 'gpl'`로 돌고, 배포물에 `tinymce-license.md`, `tinymce-notices.txt`(패키지 그대로), `GPL-2.0.txt`(golang 이미지의 `/usr/share/common-licenses/GPL-2`, sha256 `8177f97513213526df2cf6184d8ff986c675afb514d4e68a404010521b880643`), `README.md`를 같이 싣는다. 소스는 `frontend/public/static/tinymce/licenses/`, 웹 경로는 `/admin/static/tinymce/licenses/`, 이미지 안은 `/listmonk/licenses/tinymce/`다. 판과 어긋나면 단위 시험 `frontend/tests/tinymce-license.test.mjs`가 이미지 빌드를 실패시킨다. 이 저장소는 AGPL-3.0이고 GPL-2.0 이상과 같이 배포한다.
- 저장되는 본문을 5와 같게 두려고 7의 새 기본값을 고정했다(`element_format: 'xhtml'`, 표 속성은 HTML 속성, `paste_data_images: false`, `text_patterns: false`, `highlight_on_focus: false`). 7의 보안 기본값(`xss_sanitization`, `sandbox_iframes`, `convert_unsafe_embeds`)은 그대로 둔다.
- 5와 달라지는 저장 모양은 `frontend/cypress/fixtures/richtext-roundtrip.json`의 `allowed_diff`에 이유와 함께 있다(승인 2026-12-05): 취소선이 `<s>`가 되는 것, embed·object가 sandbox iframe이 되는 것, #75 공격 속성이 정화되는 것, 공백이 `&nbsp;`로 바뀌는 것.
- 기능 변화: 이미지를 골랐을 때 뜨던 자르기·뒤집기(imagetools)는 7에서 유료라 없어졌다. 툴바는 `toolbar_mode: 'wrap'`이다.
- `tinymce-vue` 3.2.8이 `editor.setMode()`를 부르는데 7에는 없어서, `RichtextEditor.vue`가 `setMode`를 `editor.mode.set`으로 잇는 한 줄을 둔다(이 라이브러리를 올릴 때 지운다). 도움말 플러그인이 언어별 keynav 리소스를 서버에 요청하지 않도록 `LANGS`의 언어마다 번들에서 가져온다(es_419, it_IT는 es, it의 별칭).
- 'Powered by Tiny' 표시는 `style.scss`로 숨긴다(자체 호스팅 GPL 사용자에게 표시는 의무가 아니다. 공식 attribution 문서).
- 시험: `frontend/cypress/e2e/richtext-editor.cy.js`(열기, 본문 27종 왕복(`script-onerror`, `v75-noscript`, `go-template-tracklink`는 `_excluded`에 사유와 함께 뺐다), 입력 후 저장, 미리보기, 링크 추적, 이미지 Embed, 소스·HTML 삽입, 표 속성, 읽기 전용).
- 다음에 TinyMCE를 올릴 때도 이 시험을 올리기 전 판에서 먼저 통과시키고, 올린 판에 그대로 돌린다. 운영 이미지 교체는 이 변경과 별도다.

### 의존성을 올릴 때

배포 이미지에 들어가는 것부터 본다. 관리 화면 번들(`frontend`, Vite가 만든 `frontend/dist`), 이메일 편집기 번들(`frontend/email-builder`를 관리 화면 정적 파일로 복사), Go 바이너리(`go.mod`에 있고 빌드에 링크되는 모듈). `Dockerfile.axm`의 최종 단계에는 그 바이너리와 정적 파일만 있고 `node_modules`는 없다. 그다음 개발 전용(Vite, ESLint, Cypress, sass, 빌드 도구의 전달 의존성)도 빌드가 깨지지 않는 패치·마이너면 함께 올린다.

- 직접 의존성은 `package.json`의 범위를 그 메이저 안에서 올린다. 메이저가 갈리는 전달 의존성(brace-expansion 1과 2, minimatch 3과 9처럼)은 한 버전으로 합치지 않고, 요청 범위가 허용하는 선만 `yarn.lock`에서 올린다. 한 버전으로 고정할 수 있는 것만 `resolutions`에 적는다.
- 화면·요청 모양이 바뀌는 판은 올리지 않는다. 예: axios 1.21은 헤더 기본값 판정이 바뀌어 1.20.0에 고정한다. 1.21.1이 올리는 `follow-redirects`는 `resolutions`로 1.16.3에 고정한다.
- 올린 뒤에는 관리 화면·이메일 편집기·공개 화면의 기존 시험으로 확인한다. 잠금 파일이 바뀌면 `axm check`와 `axm build --full` 1회. 전체 e2e는 PR의 CI(`axm-image`)가 한다.

올리지 않고 경고를 열어 두는 경우:

- 고치려면 메이저 판이 필요하다. Vue 2→3, 관리 화면 Vite 5→6, Zod 3→4, minimatch 9→11, glob 10→14, esbuild를 Vite 5가 쓰는 0.21 밖으로 올리는 것.
- 고친 버전이 없다. `insane` 2.6.2, `github.com/disintegration/imaging` 1.6.2도 패치 판이 없다.
- 우리 쓰임에서 그 경로가 없고, 고치려면 위의 메이저 판이 필요하다. 예: 관리 화면 Vite 5의 결함은 개발 서버(상당수는 Windows 전용)에만 있고 최종 이미지에는 Vite가 없다. glob 10의 AbortSignal 우회는 빌드가 신뢰할 수 없는 glob 패턴을 넘기지 않으며, 고치려면 glob 14가 필요하다. 같은 패키지의 다른 경고가 같은 메이저 안에서 고쳐지면 그 판은 올린다. axios 1.20.0은 브라우저 번들에 닿는 수정과 Node 전용 수정이 한 판에 있어 같이 올렸고, Node 전용이라는 이유만으로 1.16에 남기지 않았다.

### 업스트림 보안 수정을 골라 가져올 때

- upstream 커밋과 릴리스 노트에서 보안 수정만 본다. 기능, UI, 의존성 일괄 상승, v7 전환은 가져오지 않는다.
- 가져올 수정은 우리 코드 경로에 닿아야 한다. 인증, 공개 폼, 추적 링크, 미디어, 헤더, 쿼리. 닿지 않으면 사유만 적고 넣지 않는다.
- 고친 뒤에도 v6.2 포크의 화면·API·DB 동작이 같아야 한다. 스키마가 바뀌면 이 문서의 Go·DB 규칙을 따른다.
- 시험은 그 수정이 닿는 Go 시험·Cypress와, 잠금 파일이 바뀌었으면 `axm build --full` 1회. 전체 e2e는 PR의 CI(`axm-image`).
- LST-45는 업스트림 보안 수정만 골라 넣었다. LST-87은 업스트림 커밋이 아니라 의존성 패치다.

## 버전, 이미지와 릴리스

Git 태그 = 이미지 태그 = `v<upstream 버전>-axm.<N>`.
N은 1부터 시작하고 같은 upstream 버전 안에서 하나씩 증가한다. 예: `v6.2.0-axm.1`.
수정된 이미지는 N+1로 새로 발행한다. 이미 존재하는 릴리스 태그의 재게시는 CI가 거부한다.
`latest`는 만들지 않는다. 보조 태그는 `sha-<전체 커밋 SHA 앞 12자리>`다.
운영 기록에는 버전 태그와 digest를 함께 적고 이미지는 digest로 고정한다.

**첫 릴리스 태그와 GHCR 게시는 초기 설정 PR 머지 뒤에 수행한다.**
Squash 머지 전 태스크 커밋에 릴리스 태그를 달지 않는다.

```sh
git fetch origin --tags
# 최신 유지 브랜치의 검증된 머지 커밋에서, 사용하지 않은 번호로 실행한다.
git tag -a v6.2.0-axm.1 origin/axm/v6.2 -m 'AXM listmonk v6.2.0-axm.1'
git push origin v6.2.0-axm.1
```

`axm-image` 성공 뒤 job summary의 `ghcr.io/aegislab-dev/listmonk@sha256:…`와 태그 커밋을 기록한다.
처음 게시한 뒤 사람이 GitHub 패키지 설정에서 GHCR 패키지를 **public**으로 전환하고, 인증 없는 환경에서 pull이 되는지 확인한다.
공개 저장소라고 패키지가 자동 공개된다고 가정하지 않는다.
포크에서 Actions가 비활성화되어 있으면 사람이 Actions 탭에서 활성화해야 한다.
상속된 release/nightly/Pages/stale/Hodor/build-sanity 워크플로는 포크 브랜치에서 제거한다. GitHub Actions 목록에 옛 워크플로가 남으면 disable한다.
`.goreleaser*.yml`은 upstream 추종을 위해 보존하지만 이 포크에서 실행하지 않는다.

워크플로 동작:

- `axm/**` 대상 PR: linux/amd64 이미지 빌드 + 폐기용 Postgres 설치·기동 검사, 게시 없음.
- 수동 실행: 같은 검사만 수행, 게시 없음.
- `v*-axm.*` 태그: 엄격한 버전 형식·유지 브랜치 포함 여부·미게시 태그 확인 → 같은 검사 → GHCR 게시.
- 게시에는 `GITHUB_TOKEN`만 사용한다. DockerHub로 보내지 않는다.
- 잡 구성(LST-83): `plan`(버전·미게시 확인, 문서만 바뀐 PR 판정) → `go`(Go 시험)와 `build`(이미지 빌드·저장)가 동시에 → `browser (1)`~`(4)`(설치 smoke + 브라우저 시험 4묶음)와 `upgrade`(공식 v6.2.0 DB 업그레이드) → `publish`(태그만) → `image`(판정). 시험·게시 잡은 `build`가 저장한 이미지 파일을 sha256으로 확인해 쓰므로 시험한 이미지와 게시한 이미지가 같다. digest는 `publish` 잡 요약에 나온다.
- PR 체크로 볼 것은 `image` 하나다. 문서만 바뀐 PR(맨 위 `*.md`, `docs/**`)은 이미지 검사를 건너뛰고 `image`만 초록으로 끝난다. 태그는 언제나 전부 돈다.
- 잡 시한: `go` 30분, `build` 20분, `browser` 묶음마다 30분, `upgrade`·`publish` 15분. 한 잡이 30분 시한에 19~27분을 쓰던 때(2026-11-26~28 사이 10회 시한 초과 취소)와 달리 평소 걸리는 시간의 4배 이상을 둔다.
- OCI 라벨에는 source, url(소스 태그), revision(전체 SHA), version, licenses, created, title, 원본의 수정판이라는 description을 담는다.

### 릴리스 기록

| 릴리스 | 소스 커밋 | 이미지 digest | 마이그레이션 | 운영 적용 |
|---|---|---|---|---|
| `v6.2.0-axm.1` (2026-11-11 게시, GHCR public) | `fcba2d60cefde01e53d430516a554bff84a9132c` (#1–#8 포함) | `ghcr.io/aegislab-dev/listmonk@sha256:0ed937465fe4cc582ecb6ac21be05d7df02281d545f892212d24e9143909da4c` (linux/amd64) | `v6.2.1-axm.1`, `.2`, `.3` | 2026-11-12 12:28 KST, lists.crevasse.ai(Railway 서비스 `8960c2f9-68c5-4ed9-9179-4fbc68be6da2`) |
| `v6.2.0-axm.2` (2026-11-12 게시) | `e698d12617d59400ddc512828b22adcc4bdff6b8` (#10 가져오기 열 맞춤 화면 포함) | `ghcr.io/aegislab-dev/listmonk@sha256:90bcf2fdf20dee75df1dc3ed00e6a32da44cb4f9f8e776af7bba4a258bca0b09` (linux/amd64) | 없음 (`v6.2.1-axm.3` 그대로) | 2026-11-12 14:52 KST, 같은 서비스. upgrade는 `no upgrades to run` |
| `v6.2.0-axm.3` (2026-11-12 게시) | `54d199b446727103c8ff07fddc3a9fca0af3a20a` (#12 동적 리스트 숫자 비교 조건·뽑힌 구독자 미리보기 포함) | `ghcr.io/aegislab-dev/listmonk@sha256:4a25d36925eb535c23325eea5da00c6a2f12de02b2f4b952d491504fdda40f48` (linux/amd64) | `v6.2.1-axm.4` (DB 함수 추가·교체뿐, 테이블·시퀀스·데이터 변경 없음) | 2026-11-12 16:49 KST, 같은 서비스. upgrade는 `v6.2.1-axm.4` 1회 |
| `v6.2.0-axm.4` (2026-11-13 게시) | `80ab1ef9bb7c510ba15b9a5808cdeeeb40c06ee4` (#14 구독자 목록 추가 정보 열, #15 발송 기록, #16 가져오기 표준 항목 이름, #17 발송 중 재시작 결함 수정 포함) | `ghcr.io/aegislab-dev/listmonk@sha256:ef42125fc6fc53dcf6f5573f9e81e832f3b5ddba6e414d1cc1bcabbe3b4cecf0` (linux/amd64) | `v6.2.1-axm.5` (`lists.axm_preset` 열), `v6.2.1-axm.6` (`axm_campaign_sends` 테이블, 시퀀스 없음) | 2026-11-13 11:39 KST, 같은 서비스. upgrade는 `.5`, `.6` 각 1회. 교체 뒤 백업 역할에 새 테이블 SELECT와 기본 권한을 줌(아래) |
| `v6.2.0-axm.5` (2026-11-16 게시) | `365c1bdfca59f3eb6d874de9cc260b29dbbe4e4c` (#20 동적 리스트에서 N명 뽑기, #21 팀별 리스트 분류, #22 발송 결함 수정 포함) | `ghcr.io/aegislab-dev/listmonk@sha256:ff56035c95afb0b4a46b541cacef325497b58f33a01e8e63cc0b0892b9a306f8` (linux/amd64) | `v6.2.1-axm.7` (뽑기 테이블 2개·시퀀스 1개·함수·트리거), `v6.2.1-axm.8` (`roles` 열 2개·함수·트리거), `v6.2.1-axm.9` (`axm_suppressed_emails` 테이블·트리거, 차단 구독자 주소 해시로 채움) | 2026-11-16 23:56 KST, 같은 서비스. upgrade는 `.7`, `.8`, `.9` 각 1회. 교체 전 백업 1회, 교체 뒤 백업 1회 성공 |
| `v6.2.0-axm.6` (2026-11-17 게시) | `d492531bc493a62ac6f594eb5d94171432f8c95e` (#24 감사 기록·리스트 휴지통, #25 발송 결함 2건, #26 열 묶음 포함) | `ghcr.io/aegislab-dev/listmonk@sha256:07696836bb3a2c6b04e92fde4c9bdf889567e730fa510cdb20bc2f155c78fd88` (linux/amd64) | `v6.2.1-axm.10` (감사 테이블·시퀀스), `.11` (휴지통 테이블 2개), `.12` (열 묶음 테이블·시퀀스) | 2026-11-17 23:50 KST, 같은 서비스. `.10`·`.11`·`.12` 각 1회. 교체 전 23:48·뒤 23:57 백업 EXITED·Backup committed 확인. 새 객체 6개 SELECT 가능·미열람 객체 0(코디네이터 Query 결과). 별도 GRANT 없음. #55의 11/18 03:00 예약은 승인된 예외로 유지, running·paused 0 확인 |
| `v6.2.0-axm.7` (2026-11-19 게시) | `708799bcea2033a77c7a8f95ffdb29976019d394` (#29 캠페인 반응으로 리스트 만들기, #30 최근 N일 발송자 제외 미리보기·저장, #32 증빙용 요약 복사 포함) | `ghcr.io/aegislab-dev/listmonk@sha256:8c8edc5f642ae6663d45d8cccefb31e86788d71150dda1c35fc2f666eb523e71` (linux/amd64) | `v6.2.1-axm.13` (테이블 `axm_campaign_recent_rules` 1개·SQL 함수 2개, 시퀀스 없음) | cairn 레포(옛 이름 newsletter) 운영 기록 참조(`docs/listmonk-production-log.md`) |
| `v6.2.0-axm.8` (2026-11-23 게시) | `04c8c01cd46ba08973a1a72702054d7ed7f9cd5c` (#38 발송 전 확인 창, #46 구독자 추가·가져오기 전 주소 검증, #47 사라진 캠페인 감시(감시 코드는 cairn 레포(옛 이름 newsletter))·발송 중 삭제 제한 포함 — 중간에 #33 추적 상태 점검, #35 시험 발송 내부 주소, #36·#37·#39·#41·#43 등 axm.7 이후 병합분 전부) | `ghcr.io/aegislab-dev/listmonk@sha256:b3d04bbb2df151478daf1285a7ae00c64e6bee90efb4dd2182e7e8b48ecec119` (linux/amd64) | `v6.2.1-axm.14` (테이블 `axm_test_addresses` 1개·설정 키 `axm.test_domains`, 시퀀스 없음), `v6.2.1-axm.15` (설정 키 `axm.from_addresses`) | 2026-11-23 16:16 KST, 같은 서비스. upgrade는 `.14`, `.15` 각 1회. 교체 전·뒤 백업 EXITED·Backup committed 확인. 자세한 수치·백업 경로는 cairn 레포(옛 이름 newsletter) 운영 기록(`docs/listmonk-production-log.md`) |
| `v6.2.0-axm.9` (2026-11-24 게시) | `2f394672e557485ab45393877fe86c2a604fef24` (#34 업스트림 보안 수정 골라 넣기(LST-45), #44 미응답자 후속 메일(LST-47), #48 인원 확인 실패 고치기(LST-57), #49 이메일 검증 2단계(LST-56) 포함) | `ghcr.io/aegislab-dev/listmonk@sha256:44ee990d9dc06d7c5c26e05361dd42c92a2f8018141a16dc2c45565d165489af` (linux/amd64) | `v6.2.1-axm.16` (테이블 `axm_bounced_emails`·`axm_email_changes` 2개·함수·트리거, 시퀀스 없음), `v6.2.1-axm.17` (후속 캠페인 테이블 6개·함수 6개·트리거 6개, 시퀀스 없음) | 2026-11-24 17:03 KST, 같은 서비스(배포 `fb4565af`). upgrade는 `.16`(약 5초), `.17` 각 1회. 교체 전·뒤 백업 EXITED·Backup committed 확인. **기존 SES 반송 698건은 `meta`에 수신자 주소가 없어(`sns_message_id`·`ses_message_id`만) `.16`이 0건 이관·698건 판단 못 함으로 끝났다**. 자세한 수치·백업 경로는 cairn 레포(옛 이름 newsletter) 운영 기록(`docs/listmonk-production-log.md`) |
| `v6.2.0-axm.10` (2026-11-28 게시) | `13d7b2f2a1d98b844c9153fe6f5d7aeed374ff5c` (#56 예약 캠페인 수정 시 발송 전 점검 다시 돌리기(LST-67), #54 최근에 받은 사람 제외를 실제 발송에 적용(LST-65), #63 설치·마이그레이션 데이터 삭제 위험(LST-75), #67 보관 만료 원장 수신자 재발송 위험(LST-72), #66 Cypress 15.21.2 포함 — axm.9 이후 병합분 전부) | `ghcr.io/aegislab-dev/listmonk@sha256:12741e5819eb232f8a1dd8a31a14f3c3dca0839833727f81780365549233854f` (linux/amd64) | `v6.2.1-axm.18`(동적 리스트 인원 함수)·`.19`(표 `axm_campaign_expired_sends`)·`.20`(`campaigns.axm_legacy_send_history` 열·삭제 집계 트리거)·`.21`(표 `axm_campaign_recent_holds`·`axm_campaign_recent_hold_lanes`·판정 함수·색인)·`.22`~`.25`(최근 제외 규칙의 완료·삭제 집계 열·트리거·함수), 시퀀스 없음 | 2026-11-28 14:11 KST, 같은 서비스(배포 `c9617d2c`). upgrade는 `.18`~`.25` 각 1회(약 0.55초). 교체 전·뒤 백업 성공. 자세한 수치·백업 경로는 cairn 레포(옛 이름 newsletter) 운영 기록(`docs/listmonk-production-log.md`) |
| `v6.2.0-axm.11` (2026-11-28 게시) | `2f27a682a90213868214ab44568c252859c7f842` (#65 사업자 정보: 영문 라벨·공개 페이지 하단·수신거부 한글/영문(LST-76), #68 예약 발송 안전 보강(LST-71), #69 시험 맵 누락·Cypress 설정 경고(LST-79), #64 비주얼 에디터 굵게·밑줄·글자 크기(LST-77), #71 통계 대시보드 「열기」 칸·「?」 풍선·표본 작은 항목(LST-81), #72 CI 병렬 잡(LST-83) 포함 — axm.10 이후 병합분 전부. #70은 문서) | `ghcr.io/aegislab-dev/listmonk@sha256:4185e621ec83569b3a0ef359d963c270e67fe2e54ca0ad64429e70cd15b42abb` (linux/amd64) | 없음 (`v6.2.1-axm.25` 그대로) | 2026-11-29 00:39 KST, 같은 서비스(배포 `12a8fc94`). upgrade는 `no upgrades to run`. 교체 전·뒤 백업 성공. 자세한 수치·백업 경로는 cairn 레포(옛 이름 newsletter) 운영 기록(`docs/listmonk-production-log.md`) |
| `v6.2.0-axm.12` (2026-11-29 게시) | `fd8af3e96f1981c1325377f7c7ae065673be14a0` (#73 통계 대시보드 시각 카드 없애기·후속 메일 카드 다시 쓰기(LST-82), #75 의존성 보안 패치만(LST-87), #77 이미지 빌드 시간 단축(LST-86), #76 통계 대시보드 추이 막대·영어 폭·이름표·최근 발송 겹침(LST-85) 포함 — axm.11 이후 병합분 전부. #74는 문서) | `ghcr.io/aegislab-dev/listmonk@sha256:b9054e697afb708cb063e441ea29e9ba0fb10be0b372f9bf739145f7c4854dec` (linux/amd64) | 없음 (`v6.2.1-axm.25` 그대로) | 2026-11-29 14:55 KST, 같은 서비스(배포 `bdaf4ffb`). upgrade는 `no upgrades to run`. 교체 전·뒤 백업 성공. 자세한 수치·백업 경로는 cairn 레포(옛 이름 newsletter) 운영 기록(`docs/listmonk-production-log.md`) |
| `v6.2.0-axm.13` (2026-12-01 게시) | `b80374dc5572b4ff3516ddb76ade58a8d53fc5b0` (#79 캠페인 분석 화면 차트 단순화와 비교군 기준선(LST-88) 포함 — axm.12 이후 병합분 전부. #78은 문서) | `ghcr.io/aegislab-dev/listmonk@sha256:eefcf10fd499e58b00e93f8cdf84175f30d60fbc885fd33fd06ec2c7d2b6033b` (linux/amd64) | 없음 (`v6.2.1-axm.25` 그대로. 읽기 전용 `GET /api/stats/campaigns/:id/flow`와 `queries/axm_stats.sql`의 SELECT 3개만 늘었다) | 2026-12-01 14:39 KST, 같은 서비스(배포 `086b8b3e`). upgrade는 `no upgrades to run`. 교체 전·뒤 백업 성공. 자세한 수치·백업 경로는 cairn 레포(옛 이름 newsletter) 운영 기록(`docs/listmonk-production-log.md`) |
| `v6.2.0-axm.14` (2026-12-01 게시) | `a408e03aff5882010031c1f3212569ad43517d50` (#81 리스트 가져오기 기본 매핑을 이메일 외 미가져오기로 변경(LST-92), #82 ListSelector 최신순 정렬·높이 확대·리스트 캐시 갱신(LST-93) 포함 — axm.13 이후 병합분 전부. #80은 문서) | `ghcr.io/aegislab-dev/listmonk@sha256:20afa08443c00ce4f08ebe40ea2817add144c3c2e6645f6f728bbcfab680f228` (linux/amd64) | 없음 (`v6.2.1-axm.25` 그대로. 프런트 화면만 바뀌었다) | 2026-12-01 23:31 KST, 같은 서비스(배포 `c0beb69e`). upgrade는 `no upgrades to run`. 교체 전 23:25 백업 성공. 교체 뒤 백업은 정기 크론 12-02 03:22 KST(`bundles/2026/12/01/182151-61db8e3c5b86477395f69fb6c7dab408`)·12-03 03:22 KST(`bundles/2026/12/02/182151-1de524d5529d4f4eaf173560569bf517`)와 수동 Run now 12-03 17:01 KST(`bundles/2026/12/03/080045-19590e68190e41be981d1f4c03aadef4`) 모두 Backup committed 확인. 교체 직후 수동 백업·수치 대조는 하지 않았다. 자세한 수치·백업 경로는 cairn 레포(옛 이름 newsletter) 운영 기록(`docs/listmonk-production-log.md`) |
| `v6.2.0-axm.15` (2026-12-04 게시) | `9de0bcf0d6d28cfdadfbe50364007bfd2b2f5de9` (#84 리스트 삭제된 캠페인 팀원 권한(LST-96), #85 가져오기 상태 API(LST-97), #86 리스트 구독자 수 두 배 표시(LST-98), #87 리스트 선택 최신순·날짜(LST-100), #88 국가별 구독자 수(LST-99), #89 가져오기 주소 검사 기호 로컬·가짜 TLD(LST-103), #90 동적 리스트 무작위 N명(LST-101) 포함 — axm.14 이후 병합분 전부. #83은 문서. LST-104 제외) | `ghcr.io/aegislab-dev/listmonk@sha256:780c35a455a79db52acfed1c6c978a018b37d2ed93568a9324cf59c00da0e3d2` (linux/amd64) | `v6.2.1-axm.26` (LST-101: 표 `axm_dynamic_picks`·`axm_deleted_list_picks`, 함수 4개, 삭제 트리거 3개, `axm_dynamic_list_members` 재정의. 시퀀스 없음) | 2026-12-05 11:45 KST, 같은 서비스(배포 `17c31cea`). `.26` 1회(약 0.05초, `upgrade complete`). 교체 전 11:40 백업(`bundles/2026/12/05/024029-7fb63f3c021b455599129b3d8d8e35b8`)·뒤 11:52 백업(`bundles/2026/12/05/025221-b461410ed78e48b2a59ffdd8e027abba`) Backup committed 확인. 교체 직전·직후 가져오기 점검 모두 새 감사 행 없음. 백업 역할 미열람 0행. 자세한 수치·화면 확인은 cairn 레포(옛 이름 newsletter) 운영 기록(`docs/listmonk-production-log.md`) |
| `v6.2.0-axm.16` (2026-12-08 태그) | `c54196057d7c9255fc6b81dfd0e79215fdb0aec6` (axm.15 이후 병합분: #91 tinymce 5→7 업그레이드, #92 Bounces 화면, #94 조회식 `OR` 수정, #95 `hasSubPerm`, #96 차단자를 뽑기 리스트에 넣을 때 원본 리스트 해지 문제, #97 확인 메일은 내 리스트 몫만(LST-111), #98 구독자 조회식 사전 검사, #99 팀별 SES 테넌트 헤더 자동 부착(`.27`), #100 불안정 Cypress 시험, #101 `add-subscribers-to-lists`, #102 차단 공통 DB 기반(LST-113 0단계, `.28`·`.29`). #93은 문서) | `ghcr.io/aegislab-dev/listmonk@sha256:687c30f514b4c93568de2e906e9af567747def75629758675131463305e68051` (linux/amd64) | `v6.2.1-axm.29` (`.27` SES 테넌트 기반: `roles.axm_ses_tenant` 열, 표 `axm_campaign_ses_tenants`, 설정 `axm.ses_tenant_enabled`·`axm.ses_tenant_default`, 모두 가산적. `.28` 트리거. **`.29`는 되돌릴 수 없다**: 차단된 사람의 활성 구독 행을 `unsubscribed`로 바꾼다) | 2026-12-15 18:55 KST, 같은 서비스. `.27`·`.28`·`.29` 각 1회, `upgrade complete`. 교체 전(복원 연습용)·직전(**롤백 기준**)·뒤 백업 Backup committed 확인. 스위치 `axm.ses_tenant_enabled`는 꺼진 채(헤더 없음). **교체 시점의 가져오기 진행 상태(앱 메모리)는 직전·직후 모두 읽지 못했다**(새 가져오기 감사 행이 없다는 DB 증거만 있다). 백업 경로·수치는 cairn 레포(옛 이름 newsletter) 운영 기록(`docs/listmonk-production-log.md`) |
| `v6.2.0-axm.17` (2026-12-16 게시) | `d63654d03cf341e4f465aee251cdcbe98773015c` (axm.16 이후 병합분 전부: #105 `발송:cairn` 캠페인을 listmonk에서 시작·재개·예약하지 못하게 막기(LST-123), #107 첨부 파일 이름을 MIME 파라미터로 따옴표·RFC 2231 인코딩(LST-124). 첨부 합계 크기 검사(LST-126)는 .18로 미뤘다) | `ghcr.io/aegislab-dev/listmonk@sha256:946390736a3ea5e8c7f38e31dfa0e8f5b05245375d6213861118addc7ca9759a` (linux/amd64, `sha-d63654d03cf3`와 같은 digest) | 없음 (`v6.2.1-axm.29` 그대로) | 2026-12-16 21:44 KST, 같은 서비스. upgrade는 `no upgrades to run`. 교체 직전·직후 백업 Backup committed 확인, 교체 전후 구독자·캠페인·리스트·구독 행 수 불변. 교체 시점의 가져오기 진행 상태(앱 메모리)는 직전·직후 모두 읽지 못했다. 새 가져오기 감사 행이 없고 교체 전후 가져오기 요청 로그도 없어, 「로그·감사 증거상 진행 중인 가져오기는 없었다(직접 확인 아님)」로 기록하고 닫았다(이강주 결정 2026-12-17). 다음 교체부터 상태 API 조회 토큰을 별도 승인으로 받아 직접 읽는다. 교체 뒤 운영 확인(2026-12-17): 내부 수신자 1명 시험 캠페인의 첨부 `[Both-Gift-Sets]-…pdf`(따옴표)와 한글 이름(RFC 2231)이 SES를 거쳐 이름·내용 그대로 도착했고, `발송:cairn` 태그 캠페인의 시작·예약·재개 요청은 모두 400으로 거절되고 발송 0이었다. 자세한 수치·백업 경로는 cairn 레포(옛 이름 newsletter) 운영 기록(`docs/listmonk-production-log.md`) |

**axm.17 이후(2026-12-16)의 롤백 기준: `v6.2.0-axm.16` 이미지로 바꾸기만 한다.** axm.16의 digest는 `ghcr.io/aegislab-dev/listmonk@sha256:687c30f514b4c93568de2e906e9af567747def75629758675131463305e68051`다. axm.17은 마이그레이션이 없어 DB는 `.29` 그대로고, axm.16은 `no upgrades to run`으로 기동한다(2026-12-16 게시 이미지로 폐기용 PG18에서 axm.16 데이터 → axm.17 → axm.16 → axm.17 왕복을 운영 시작 순서로 띄워 `/health` 200까지 확인. 운영 데이터로는 시험하지 않았다). 교체 직전 백업 복원은 데이터가 손상됐을 때만 한다. 되돌린 동안 사라지는 것: `발송:cairn` 캠페인 시작·재개·예약 막기(LST-123 — listmonk에서 다시 시작할 수 있어 Cairn과 중복 발송될 수 있다), 첨부 이름 MIME 처리(LST-124 — 대괄호·공백 같은 문자가 든 이름의 첨부는 따옴표 없이 나가 SES가 554로 거절한다). axm.16보다 더 내려가는 경우에만 아래 axm.16 기준을 따른다.

(axm.16 교체 때의 기준) **axm.16 이후(2026-12-15)의 롤백 기준: 「`v6.2.0-axm.15` 이미지 + 교체 직전 마지막 백업 복원」이다. 이미지만 되돌리지 않는다.** axm.15의 digest는 `ghcr.io/aegislab-dev/listmonk@sha256:780c35a455a79db52acfed1c6c978a018b37d2ed93568a9324cf59c00da0e3d2`다. axm.16은 `.29`를 적용했고 `.29`가 바꾼 구독 행(교체 전 차단자의 활성 구독과 휴지통 행의 이전 상태)은 이미지 롤백으로 복구되지 않는다. 복구는 axm.16 교체 직전에 커밋된 마지막 백업 묶음(경로는 cairn 레포(옛 이름 newsletter) 운영 기록)을 복원해서 한다. 그 백업 이후 교체까지의 운영 쓰기만 복원 때 잃을 수 있고, 교체 뒤의 쓰기는 모두 잃는다. axm.15는 기록된 `.29`가 자기 최고 `.26`보다 높아 `no upgrades to run`으로 기동한다고 보지만 **운영 데이터로 시험하지 않았다**(복원 연습용 백업을 격리 PG18에 복원한 데이터에서 axm.15 기동·건수 일치만 확인했다). 복원본에는 백업 읽기 역할의 권한과 기본 권한이 따라오지 않으므로(`--no-owner --no-acl`) 복원 직후 `infra/railway/backup-readonly-role.sql`과 `news46-backup-default-privileges.sql`을 cairn 레포(옛 이름 newsletter)의 절차대로 다시 적용한다. 아래는 axm.15 교체 때의 기준이며 axm.16 이후에는 적용하지 않는다.

(axm.15 교체 때의 기준) 직전 운영 이미지는 **`v6.2.0-axm.14`**의 digest `ghcr.io/aegislab-dev/listmonk@sha256:20afa08443c00ce4f08ebe40ea2817add144c3c2e6645f6f728bbcfab680f228`다. 서비스 이미지를 이 digest로 바꾸고 재배포한다. axm.15는 `v6.2.1-axm.26`을 적용하고 axm.14는 마지막 마이그레이션이 `.25`라, axm.14는 기록된 `.26`을 보고 `no upgrades to run`으로 기동한다(2026-12-04 로컬 폐기용 Postgres에서 axm.15가 `.26`으로 올린 DB에 axm.14를 운영 시작 명령으로 띄워 `/health` 200까지 확인. 운영 데이터로는 시험하지 않았다). `.26`의 표·함수·트리거는 남고 axm.14는 읽지 않는다. **되돌리기 전에 인원 제한(`pick`)이 있는 동적 리스트가 있는지 확인한다**: 있으면 되돌린 직후에는 `axm_dynamic_list_members`가 뽑힌 사람만 읽어 발송 대상이 그대로지만, **axm.14 화면에서 그 리스트를 저장하면 무엇을 바꾸든(이름만 바꿔도) `pick`이 사라져 제한이 풀리고 발송 대상이 조건에 맞는 전원으로 늘어난다**(공개 이미지로 재현: 4명 중 1명 제한 리스트를 axm.14로 띄워 이름만 바꿔 저장 → 멤버 1명→4명). `pick` 리스트가 있으면 되돌린 동안 그 리스트를 저장하지 않고, 쓰는 예약·진행 중 캠페인은 되돌리기 전에 초안으로 내리거나 멈춘다. 이미 풀렸다면 axm.15로 올린 뒤 「다시 뽑기」로 제한을 새로 저장한다. 되돌린 동안 사라지는 것: 가져오기 상태 API(LST-97), 국가별 구독자 수(LST-99), 리스트 선택 날짜 표시(LST-100), 기호 로컬·가짜 TLD 거절(LST-103), 동적 리스트 인원 제한(LST-101), 리스트 구독자 수 두 배 표시 수정(LST-98), 지워진 리스트 캠페인의 팀원 권한(LST-96).

이전 기준 `v6.2.0-axm.13`:
 digest `ghcr.io/aegislab-dev/listmonk@sha256:eefcf10fd499e58b00e93f8cdf84175f30d60fbc885fd33fd06ec2c7d2b6033b`다. 서비스 이미지를 이 digest로 바꾸고 재배포한다. axm.13과 axm.14는 마지막 마이그레이션이 같아(`v6.2.1-axm.25`) axm.13은 `no upgrades to run`으로 기동한다(2026-12-01 로컬 폐기용 Postgres에서 axm.13이 설치한 DB에 axm.14를 운영 시작 명령으로 띄워 `/health` 200까지 확인. 반대 방향은 같은 `.25`라 같다고 보지만 시험하지 않았다. 운영 데이터로는 시험하지 않았다). 기존 시작 명령은 유지하며 옛 이미지로 `--upgrade`를 별도로 실행하지 않는다.

axm.14는 표·열·함수·트리거를 만들지 않고 서버 코드도 바꾸지 않으므로(프런트 화면만 바뀐다) 되돌려도 DB에 남는 새 객체는 없다. 되돌린 동안 사라지는 것: CSV 가져오기 열 맞춤 화면의 새 기본값(이메일 열만 켜고 나머지는 「가져오지 않음」, 표준 항목으로 인식된 열 표시, 「표준 항목으로 인식된 열 N개 켜기」·「모두 가져오지 않음으로 되돌리기」 버튼, 덮어쓰기 경고 문구)이다(LST-92). 열 맞춤이 이전 기본값으로 돌아가므로 되돌린 동안 가져오기 전에 열 맞춤을 눈으로 확인한다. ListSelector 의 최신순 정렬·정확히 같은 이름 우선·더 큰 선택창 높이와 리스트를 새로 만든 뒤 선택창 캐시 갱신도 이전 동작으로 돌아간다(LST-93).

그 이전 기준 `v6.2.0-axm.12`(`ghcr.io/aegislab-dev/listmonk@sha256:b9054e697afb708cb063e441ea29e9ba0fb10be0b372f9bf739145f7c4854dec`)로 되돌리면 axm.14에서 사라지는 것에 더해 axm.13의 것도 사라진다. axm.12와 axm.13은 마지막 마이그레이션이 같아(`v6.2.1-axm.25`) axm.12는 `no upgrades to run`으로 기동한다(2026-12-01 로컬 폐기용 Postgres에서 axm.12가 설치한 DB에 axm.13을, axm.13이 설치한 DB에 axm.12를 운영 시작 명령으로 띄워 `/health` 200까지 확인. 운영 데이터로는 시험하지 않았다).

axm.13은 표·열·함수·트리거를 만들지 않으므로 되돌려도 DB에 남는 새 객체는 없다. 되돌린 동안 사라지는 것: 통계 화면의 「발송 후 흐름」 한 차트(열람·클릭·반송 탭, 24·72시간·첫 24시간 몫, 일별 보기, 여러 캠페인 겹쳐 보기)와 비교군 기준선(같은 팀·발송 ±50%·6개월 비교군의 중앙값 점선·25~75% 띠, 「비교군 부족」 표시), 링크 3개 미만 한 줄 표시(LST-88)다. 분석 화면은 axm.12의 차트 3개와 도넛 3개로 돌아가고, 읽기 전용 `GET /api/stats/campaigns/:id/flow`도 없어진다.

그 이전 기준 `v6.2.0-axm.11`(`sha256:4185e621ec83569b3a0ef359d963c270e67fe2e54ca0ad64429e70cd15b42abb`)로 되돌리면 axm.14·axm.13에서 사라지는 것에 더해 axm.12의 것도 사라진다. 아래 axm.11 기준 설명을 따른다.

(axm.11 기준 설명) axm.11과 axm.12는 마지막 마이그레이션이 같아(`v6.2.1-axm.25`) axm.11은 `no upgrades to run`으로 기동한다(2026-11-29 로컬 폐기용 Postgres에서 axm.12가 설치한 DB에 axm.11을 운영 시작 명령으로 띄워 `/health` 200까지 확인. 운영 데이터로는 시험하지 않았다). 기존 시작 명령은 유지하며 옛 이미지로 `--upgrade`를 별도로 실행하지 않는다.

axm.12는 표·열·함수·트리거를 만들지 않으므로 되돌려도 DB에 남는 새 객체는 없다. 되돌린 동안 사라지는 것: 통계 대시보드의 시각 카드 제거·후속 메일 카드 다시 쓰기(LST-82), 추이 막대 12개 제한·「집계 중」 표시·이름 칸 폭·최근 발송 겹침의 전체 이름과 팀 이름표·머리글 줄바꿈 고침(LST-85), 의존성 보안 패치(LST-87)다. 이미지 빌드 시간 단축(LST-86)은 CI 쪽이라 운영 동작과 무관하다.

그 이전 기준 `v6.2.0-axm.10`(`sha256:12741e5819eb232f8a1dd8a31a14f3c3dca0839833727f81780365549233854f`)으로 되돌리면 axm.12에서 사라지는 것에 더해 axm.11의 것도 사라진다. 아래 axm.10 기준 설명을 따른다.

(axm.10 기준 설명) axm.10과 axm.11은 마지막 마이그레이션이 같아(`v6.2.1-axm.25`) axm.10은 `no upgrades to run`으로 기동한다(2026-11-29 로컬 폐기용 Postgres에서 axm.11이 설치한 빈 DB에 axm.10을 운영 시작 명령으로 띄워 확인. 운영 데이터로는 시험하지 않았다). 기존 시작 명령은 유지하며 옛 이미지로 `--upgrade`를 별도로 실행하지 않는다.

axm.11은 표·열·함수·트리거를 만들지 않으므로 되돌려도 DB에 남는 새 객체는 없다. 되돌린 동안 사라지는 것: **예약 발송 안전 보강(LST-71)** — 받는 리스트·받는 사람이 없는 일반 캠페인의 시작·예약 거절, 예약 시각에 보낼 사람이 없는 예약 캠페인을 초안으로 돌리기, 예약 캠페인의 수신거부 링크를 없애는 템플릿 수정과 From을 빼는 보내는 주소 목록 변경 거절, 초안·일시정지 저장의 행 잠금 — 과 비주얼 에디터의 굵게·밑줄·글자 크기 도구(LST-77), 공개 페이지 하단의 사업자 정보와 영문 라벨(LST-76), 통계 대시보드 표·「?」 풍선 정리(LST-81)다. 되돌리기 전에 받는 리스트가 모두 삭제된 예약 캠페인이 있으면 초안으로 내린다(axm.10은 그런 캠페인을 `scheduled`로 계속 두고, 나중에 누가 구독하면 그 사람에게 보낸다. 위 LST-71 절 2번). axm.11 에디터로 서식을 넣어 저장한 본문은 axm.10에서도 같게 나가지만 axm.10 에디터로 다시 열면 Text 칸에 태그가 글자로 보인다(위 LST-77 절).

그 이전 기준 `v6.2.0-axm.9`(`sha256:44ee990d9dc06d7c5c26e05361dd42c92a2f8018141a16dc2c45565d165489af`)로 되돌리면 그에 더해 **최근에 받은 사람 제외의 실제 발송 적용(LST-65)**, 예약 편집 때 발송 전 점검 다시 돌리기(LST-67), 보관 만료 원장 수신자 재발송 방지(LST-72), 설치·마이그레이션 데이터 보호(LST-75)가 사라진다. `.18`~`.25`의 표 3개(`axm_campaign_expired_sends`·`axm_campaign_recent_holds`·`axm_campaign_recent_hold_lanes`)·열·함수·트리거는 DB에 남고 axm.9는 읽지 않으며, axm.9는 더 높은 migrations 기록(`v6.2.1-axm.25`)을 보고 `no upgrades to run`으로 기동할 것으로 본다(axm.9로의 왕복은 시험하지 않았다). 되돌리기 전에 최근 제외 규칙이 있는 예약·진행 중 캠페인은 초안으로 내린다(axm.9는 규칙을 발송에 쓰지 않는다). 이전 기준 `v6.2.0-axm.8`(`sha256:b3d04bbb2df151478daf1285a7ae00c64e6bee90efb4dd2182e7e8b48ecec119`)로 되돌리는 절차(후속 예약 캠페인 초안화, 트리거 `axm_followup_recount`·`axm_followup_finished` 삭제)는 위 LST-47 「운영 반영 때」와 같다. 운영에서의 실제 백업 경로와 수치는 cairn 레포(옛 이름 newsletter) 운영 기록에 있다.

이전 롤백 기준은 `v6.2.0-axm.4`(`sha256:ef42125fc6fc53dcf6f5573f9e81e832f3b5ddba6e414d1cc1bcabbe3b4cecf0`)였다. 그 이미지의 `.9` DB 기동도 이전 릴리스에서 dev 왕복으로 확인했다. `.7`~`.9` 테이블·열·함수·트리거는 남아 차단 주소 차단·팀 역할 연결이 계속되며, axm.4 화면·API는 팀·뽑기·버전 2 동적 리스트를 다루지 못한다. `v6.2.0-axm.3` 이하로 되돌릴 때는 실행 중인 캠페인을 먼저 일시정지한다(아래 LST-20 절).

**백업 역할의 기본 권한 (2026-11-13 운영 적용).** 운영 DB의 테이블·시퀀스는 앱이 접속하는 역할 `postgres`가 만든다. 그 역할이 `public`에 새로 만드는 테이블과 시퀀스에는 `newsletter_backup`의 SELECT가 자동으로 붙는다.

```sql
ALTER DEFAULT PRIVILEGES FOR ROLE postgres IN SCHEMA public GRANT SELECT ON TABLES TO newsletter_backup;
ALTER DEFAULT PRIVILEGES FOR ROLE postgres IN SCHEMA public GRANT SELECT ON SEQUENCES TO newsletter_backup;
```

그래서 다음 릴리스부터는 마이그레이션이 테이블을 만들어도 따로 GRANT할 필요가 없다. 그래도 교체 뒤에는 백업 역할이 못 읽는 테이블·시퀀스가 0개인지 조회하고 백업을 한 번 돌린다. 앱의 접속 역할을 바꾸거나 다른 스키마에 테이블을 만들면 이 설정이 닿지 않는다.
포크 이전으로 되돌릴 때의 기준은 `listmonk/listmonk@sha256:f535d59e14991337a9f2d570273685378ae86b0d7698c3e00da444e3bc205286`(공식 v6.2.0)이다.
공식 이미지는 더 높은 migrations 기록을 보고 upgrade 없이 기동하며, 포크 컬럼·함수·트리거는 남는다(운영 백업 사본과 합성 DB에서 확인).
운영 Railway 시작 명령이 기동마다 `--upgrade --yes`를 실행하므로 이미지 교체가 곧 마이그레이션 실행이다. 교체 전에 발송·가져오기 중지와 백업을 확인한다.

## 로컬 빌드와 검증

빌더는 **Node 24.22.2 / Go 1.26.1 / Yarn 1.22.22**, 런타임은 **Alpine 3.23.4**로 고정한다.
두 프론트에서 `yarn install --frozen-lockfile`을 사용한다.
Cypress 실행 파일은 이미지 빌드에 필요 없어 자동 다운로드를 생략한다.
Cypress 는 **15.21.2**다(LST-78). CI 러너의 Chrome 이 158 로 오른 뒤(2026-11-27) 15.8.1 에서는 두 번째 spec 시작 때 「`*` is not a valid URL」, `cy.clock` 이 페이지에 먹지 않는 실패가 났다(cypress-io/cypress#35195, 15.21.2 에서 수정).
로컬 검사 도구(`scripts/axm/axm`)의 `cypress/included` 이미지 태그도 같은 판으로 맞춘다.

```sh
docker build --platform linux/amd64 -f Dockerfile.axm \
  --build-arg VERSION=v6.2.0-axm.0-local \
  --build-arg COMMIT="$(git rev-parse --short HEAD)" \
  -t listmonk-axm:local .
docker run --rm --entrypoint ./listmonk listmonk-axm:local --version
```

`VERSION`과 `COMMIT`은 필수다. PR·수동 빌드는 `v6.2.0-axm.0-pr…`로 구별하며 릴리스용 정규식에 맞지 않아 게시할 수 없다.
릴리스 작업에서는 Git 태그를 VERSION으로 넘기고 COMMIT은 `git rev-parse --short HEAD` 결과를 쓴다.
이미지 보조 태그의 12자리 SHA와 바이너리의 short SHA는 별개다.

React 이메일 빌더 → Vue 관리 프론트 → Go 바이너리 → **stuffbin 패킹**을 `make dist`로 실행한다.
프론트만 고쳐도 바이너리와 이미지를 다시 빌드해야 한다. `go build`만 실행하거나 `.vue` 파일을 런타임에 복사하면 배포되지 않는다.
upstream `Makefile`·`Dockerfile`은 보존한다. Go 변경이 허용되는 후속 태스크도 `Dockerfile.axm`으로 전체 빌드한다.
런타임의 `/listmonk`, `config.toml`, entrypoint, 포트 9000, 기본 명령 `./listmonk`은 공식 이미지와 같다.

### 로컬 검사: 바뀐 부분만 (LST-51)

여러 태스크가 한 PC 에서 같이 검사하면 CPU 가 몰리므로, 로컬에서는 `scripts/axm/axm check` 로 **바뀐 파일에 닿는 spec·Go 시험만** 돌리고 전체 e2e 와 위의 운영 방식 이미지 빌드는 PR 의 CI 가 한다. Go 모듈·빌드 캐시, 프론트 dist, 시험용 베이스 이미지(`listmonk-axm-base`)는 `~/.cache/listmonk-axm` 에서 태스크끼리 같이 쓴다. 시험 이미지는 같은 `make dist` 와 같은 런타임 단계(`scripts/axm/runtime.Dockerfile`)로 만들지만 `Dockerfile.axm` 으로 만든 것은 아니다. 운영 방식 빌드는 `axm build --full`. 규칙은 `AGENTS.md`, 바뀐 파일 → spec 표는 `scripts/axm/test-map.json`.

CI는 빈 Postgres 17에 `--install --idempotent --yes` 후 `/health`, `/admin/login`, 임베드된 관리 JS 번들, 버전 출력과 라이선스 파일을 확인한다.
프론트 lint는 `yarn build`의 prebuild에서 실행한다. `go test ./...`(크롤러 차단·메일 경로 예외·robots.txt·사업자정보 푸터, DB 시험 포함)는 axm-image 의 go 잡이 풀 리퀘스트와 릴리스 태그에서 돈다. 이미지 빌드는 같은 시험을 반복하지 않는다. 새 설치의 사업자정보 설정 기본값과 공식 v6.2.0 설치 DB에서 포크 이미지로 `--upgrade --yes`(반복 실행 포함) 후 설정 행·마이그레이션 번호·기동을 검사한다.

## 소스 제공과 배포

- 관리 화면 하단에는 `listmonk {version} · 소스 코드 · AGPL-3.0`를 표시한다. 포크 버전의 링크는 해당 버전 Git 태그다. 일반 개발 버전은 저장소 첫 화면으로 연결한다.
  버전은 Settings와 동일한 기존 `/api/config`의 `serverConfig.version`을 사용한다. 기존 `import.meta.env.VUE_APP_VERSION`은 v6.2.0 Vite 설정에서 노출되지 않으므로 사용하지 않는다.
- 공개·로그인 화면의 기존 Powered by listmonk 뒤에도 소스 링크를 표시한다. 공개 템플릿에는 버전 값이 없어 저장소 첫 화면으로 연결한다. **배포 버전별 소스는 `v6.2.0-axm.N` 태그**에서 제공한다.
- 소스 링크·기존 저작권·라이선스 고지를 지우지 않는다. 이미지에는 LICENSE·README·이 문서를 포함한다. 배포한 버전의 태그·소스·빌드 스크립트·lockfile을 보존한다.
- 비밀값, 실제 명단·이메일·속성값을 저장소에 넣지 않는다. 공개 키 카탈로그에도 공개하면 안 되는 내부 용어를 넣지 않는다.
- `--static-dir`로 공개 템플릿을 덮어쓰면 해당 템플릿에도 소스 링크가 필요하다.
- Railway 이미지 교체는 별도 승인 범위다. 이전 deployment와 이미지 digest·환경·시작 명령을 기록하고, DB·미디어 백업과 폐기용 환경 검증 후 진행한다. 기존 Custom JS/CSS의 중복 기능도 확인한다.
- 이미지 롤백은 가져온 구독자 데이터·해지·차단 상태를 되돌리지 않는다. DB에 저장된 Custom JS/CSS도 이미지 교체만으로 복원되지 않는다.

## 공개 콘텐츠 크롤러 정책 (LST-6)

`/robots.txt`는 기존 `static/public/static/robots.txt`를 읽는 Go 핸들러에서 제공한다. 일반 검색엔진에는 `/subscription/form` 허용과 기존 `/subscription/`·`/campaign/`·`/link/` 금지를 유지하고 `/archive`·`/archive.xml` 금지를 추가했다. AI 전체 금지 그룹은 `cmd/crawlers.go`의 단일 상수 목록에서 덧붙인다. 목록의 출처·확인일·레거시 이름은 그 상수 주석에 있다. 정적 파일만 복사해서는 이 그룹이 추가되지 않으므로 전체 이미지를 다시 빌드한다.

같은 목록을 대소문자 구분 없는 UA 부분 문자열로 비교해 홈·구독 폼·공개 캠페인 보기·아카이브 HTML/RSS·공개 아카이브 API에서 **403**을 반환한다. 아카이브 HTML/RSS/API와 캠페인 보기는 `X-Robots-Tag: noindex`를 제공한다. 응답 캐시가 UA별 허용/차단을 섞지 않도록 보호 경로에 `Vary: User-Agent`를 붙인다. 차단 로그에는 프로세스 시작 이후 누적 건수만 기록하며 UA·IP·URL·쿼리·구독자 식별자를 남기지 않는다.

**수신거부 GET/POST(원클릭 List-Unsubscribe POST 포함), 구독 확인 GET/POST, 개인정보 내보내기·삭제, `/link/` 추적 리다이렉트, `/campaign/:campUUID/:subUUID/px.png` 열람 픽셀은 UA 차단을 적용하지 않는다.** Gmail·Outlook·보안 스캐너가 같은 UA로 접근해도 기존 처리를 거친다. 관리 화면·로그인·인증 API와 구독 API도 기존 인증·동작을 유지한다.

robots.txt와 noindex는 권고일 뿐 강제 차단이 아니다. UA 미들웨어는 알려진 이름을 밝히는 요청만 막으며, UA를 위장하거나 생략한 크롤러와 이미 수집된 데이터는 막거나 회수할 수 없다. Google-Extended·Applebot-Extended는 별도 HTTP UA가 아닌 사용 목적 제어 토큰이므로 Googlebot·Applebot의 AI 활용을 UA로 구분할 수도 없다. 완전한 차단을 목표로 하려면 CDN/WAF(Cloudflare 등)의 봇 검증·접근 제어가 필요하며, 그때에도 메일 필수 경로 예외를 유지해야 한다. 이 변경은 DB 마이그레이션이 없고 운영 배포는 LST-5 이후 별도 범위다.

## Go·DB 변경 규칙

기본 범위는 프론트 변경이다. Go·SQL 변경은 태스크가 명시적으로 허용했을 때만(LST-4, LST-6 크롤러 차단, LST-7 사업자정보 푸터 등) 최소 범위로 수행하고, upstream에 낼 수 있는 구조를 유지한다(실제 기여는 별도 결정).

포크 전용 마이그레이션 번호는 **`v<기반 upstream 버전의 패치+1>-axm.<N>`**이다.
v6.2.0 기반이면 `v6.2.1-axm.1`, `v6.2.1-axm.2` 이후 빈 번호를 사용한다. `.2`는 LST-8 발신 주소, `.3`은 LST-4 동적 리스트, `.4`는 LST-12 동적 리스트 숫자 조건, `.5`는 LST-15 리스트의 열 묶음, `.6`은 LST-19 캠페인 발송 기록, `.7`은 LST-23 뽑기·제외 리스트, `.8`은 LST-24 팀 역할, `.9`는 LST-24 차단 주소 기록, `.10`은 LST-27 감사 기록, `.11`은 LST-27 리스트 휴지통, `.12`는 LST-17 열 묶음 테이블, `.13`은 LST-34 최근 발송 제외 규칙, `.14`는 LST-41 시험 발송 허용 도메인 설정, `.15`는 LST-49 보내는 주소 목록 설정, `.16`은 LST-56 반송 이력 주소 표, `.17`은 LST-47 후속 캠페인 연결 테이블이다. `.18`은 LST-67 동적 리스트의 전체 구성원 조회를 개선한다. `.19`와 `.20`은 LST-67의 삭제된 발송 원장 집계를 추가한다. `.21`은 LST-65 최근 제외 기록 테이블과 판정 함수, `.22`는 완료 제외 수, `.23`은 삭제된 제외 인원, `.24`는 재개 시 기존 수신자 조회, `.25`는 구독자 삭제로 원장에서 사라진 수신 인원 집계를 추가한다. `.26`은 LST-101 동적 리스트 인원 제한(뽑힌 사람 표 2개·함수·트리거와 `axm_dynamic_list_members` 재정의)이다.
이미지 태그 `v6.2.0-axm.N`과 다른 번호다.

**번호가 순서대로 나오지 않아도 된다.** 예: `.12`(LST-17)가 `.10`·`.11`(LST-27)보다 먼저 나가도 된다(실제로는 LST-27이 먼저 병합되어 `.10`·`.11`이 `.12` 앞에 있다). `cmd/upgrade.go`의 `pendingMigrations`는 upstream 규칙(기록된 가장 높은 버전보다 높은 것)에 **기록에 없고 가장 오래된 기록보다 높은 것**을 더해 실행한다. 그래서 `.12`까지 올라간 DB는 나중에 `.10`·`.11`이 이미지에 들어오면 `--upgrade`(또는 기동 시 「pending database upgrade」 확인)에서 그 둘을 실행한다(시험: `cmd/upgrade_pending_test.go`). 새로 설치한 DB는 마지막 버전 하나만 기록하므로 그보다 낮은 번호는 지난 이력으로 보고 건너뛴다. 단 이 규칙을 모르는 이전 이미지(axm.9 이하 등)로 되돌린 DB에서는 이전 규칙(가장 높은 기록 기준)대로 움직이므로, 번호가 순서 없이 들어간 DB는 이전 이미지로 `--upgrade`하지 않는다. 마이그레이션은 두 번 실행해도 안전해야 한다(`IF NOT EXISTS`).
`golang.org/x/mod/semver` 순서는 다음과 같다.

```text
v6.2.0 < v6.2.1-axm.1 < v6.2.1-axm.2 < v6.2.1-axm.3 < v6.2.1-axm.4 < v6.2.1-axm.5 < v6.2.1-axm.6 < v6.2.1-axm.7 < v6.2.1-axm.8 < v6.2.1-axm.9 < v6.2.1-axm.10 < v6.2.1-axm.11 < v6.2.1-axm.12 < v6.2.1-axm.13 < v6.2.1-axm.14 < v6.2.1-axm.15 < v6.2.1-axm.16 < v6.2.1-axm.17 < v6.2.1-axm.18 < v6.2.1-axm.19 < v6.2.1-axm.20 < v6.2.1-axm.21 < v6.2.1-axm.22 < v6.2.1-axm.23 < v6.2.1-axm.24 < v6.2.1-axm.25 < v6.2.1 < v6.3.0 < v7.0.0
```

공식 안정 버전 마이그레이션보다 먼저 정렬되고 번호도 겹치지 않는다. upstream의 미래 prerelease 마이그레이션을 도입할 때에는 그 목록과의 실제 정렬도 확인한다.
`+axm` build metadata는 비교에서 무시되어 실행되지 않으므로 쓰지 않는다.

- 파일: `internal/migrations/v6.2.1-axm.N.go`, 함수: `V6_2_1_axm_N`. `cmd/upgrade.go`의 `migList` 맨 끝에 추가하며 semver 오름차순을 유지한다.
- 이미 게시된 이미지의 마이그레이션 내용·번호를 바꾸지 않는다.
- 모두 멱등(`IF NOT EXISTS` 등)으로 쓴다. 새 기반으로 포팅할 때에는 `v7.0.1-axm.N`처럼 다시 번호를 매겨도 기존 운영 DB에서 재실행이 안전해야 한다.
- **추가만 허용한다**: 새 nullable 컬럼(또는 LST-15처럼 기본값이 있어 이전 이미지의 INSERT가 그대로 되는 컬럼), 테이블, 인덱스, 태스크가 명시한 DB 함수·트리거(LST-4). upstream 컬럼의 이름·타입·제약을 바꾸지 않는다.
- 같은 변경을 `schema.sql`에도 반영한다. 새 설치는 schema.sql만 실행하고 마지막 마이그레이션 번호를 기록한다.
- **새 테이블·시퀀스를 만드는 마이그레이션은 운영 백업 역할의 읽기 권한을 함께 챙긴다.** 운영 백업 역할 `newsletter_backup`은 개체마다 SELECT를 받았고 기본 권한이 없어서, 새 테이블에 권한이 없으면 백업 덤프가 실패한다(`.2`의 `sender_addresses`에서 겪음, LST-13). 릴리스 설명과 이 문서의 해당 절에 필요한 GRANT 문을 적고, 이미지 교체 뒤 권한을 확인한 다음 백업을 한 번 돌려 본다. 새 개체에 권한이 자동으로 가게 하는 일은 NEWS-37에서 다룬다. 그 조치가 적용된 뒤에도 교체 뒤 권한 확인은 한다.
- `queries/*.sql`의 기존 쿼리 이름과 인자 순서를 유지하고, 필터가 없는 리스트의 동작을 바이트 단위로 유지한다.
- `settings.migrations`의 마지막 번호보다 큰 것만 실행한다. pending migration이 있으면 부팅을 거부한다.
- 공식 v6.2.0으로 복귀하면 포크 컬럼은 남지만, 더 높은 기록 번호를 보고 대기 마이그레이션이 없다고 판단한다. LST-4는 공식 이미지에서도 동적 리스트 캠페인이 0명으로 끝나도록 제외 전용 행과 DB 트리거를 둔다.
- 마이그레이션이 있는 릴리스는 릴리스 설명에 명시한다. 교체 전 DB 백업 → `./listmonk --upgrade --yes` → 기동. 프론트만 바뀐 릴리스에는 마이그레이션이 없다.
- **되돌릴 수 없는 마이그레이션은 릴리스 설명에 「다운그레이드 불가, 백업 복원으로 복구」라고 적는다.** 지금까지 그 목록은 `.29`(LST-117: 구독 행의 차단 상태 열·제약, 현재 차단된 사람의 활성 행 정리)다. 이미지를 되돌려도 DB에 남는 새 열·제약·트리거는 옛 쿼리와 맞지 않으므로 되돌리는 SQL을 만들지 않았다. 복구 = 올리기 직전에 받은 백업을 복원하고 **이전 이미지**로 띄우는 것이다(백업 뒤에 쌓인 변경은 사라진다). 그래서 이 릴리스는 백업이 실제로 복원되는지 확인한 뒤에 올린다(`pg_dump`를 SELECT 권한만 있는 백업 역할로 받아 빈 DB에 복원하고 기동해 보는 리허설).
- 첫 포크 마이그레이션을 추가한 LST-7에서 CI에 **새 설치와 공식 v6.2.0 스키마에서의 upgrade** 시험을 함께 추가했다. 후속 마이그레이션도 두 경로를 유지한다.

## 캠페인 사업자정보 자동 푸터 (LST-7)

설정 → 사업자정보에 전역 한 세트를 입력하고 켜면, 서버가 이메일 캠페인의 렌더링된 본문에 사업자정보를 자동으로 붙인다. 설정 key는 `axm.business_footer`이며 기본값은 꺼짐·모든 항목 빈 문자열이다. 켜려면 상호·주소·전화·이메일을 모두 입력해야 한다. 대표자·사업자등록번호·추가 문구는 선택이다. 실제 값은 설정에만 입력하고 저장소에 넣지 않는다.

- 실제 캠페인 발송·테스트 발송·관리 미리보기·브라우저에서 보기·공개 아카이브의 메일 본문에 동일하게 적용한다. `email`과 `email-…` 메신저만 대상이다.
- HTML(richtext/html/markdown/visual)은 마지막 `</body>` 앞, 닫는 body 태그가 없으면 끝에 붙인다. plain 및 기존 대체 텍스트는 끝에 붙인다. 없는 대체 텍스트를 만들지 않는다.
- 입력값은 HTML 이스케이프하며 추가 문구의 줄바꿈만 보존한다. 값은 입력 그대로 표시한다. 라벨은 LST-76부터 인스턴스 언어와 관계없이 영문(`en.json`의 `email.businessFooter.*`: Representative, Business registration no., Phone, Email)이다(`businessFooterI18n`). 해외 수신자가 있어 값도 영문으로 입력하기로 했다(2026-11-27 이강주).
- 사업자등록번호가 입력돼 있고 본문에 그 문자열이 이미 있으면 그 본문에는 삽입하지 않는다(HTML/텍스트 각각 판단). 등록번호가 없거나 표현이 다르면 중복을 감지하지 못하므로 기존 템플릿의 사업자정보는 직접 정리한다.
- 수신거부 링크·문구·헤더는 변경하지 않는다. 본문의 수신거부 링크는 기존 템플릿의 `{{ UnsubscribeURL }}`에 달려 있으며 이 기능이 추가하지 않는다. 기본 템플릿에서는 기존 수신거부/브라우저 보기 안내 뒤에 배치된다.
- 트랜잭션·구독 확인·알림 메일과 이메일 외 메신저에는 적용하지 않는다. 법적 표기 충족 여부는 사람이 확인하며 제목 `(광고)` 표기는 범위 밖이다.
- **공개 페이지 하단(LST-76)**: 설정이 켜져 있으면 구독 폼·수신거부·구독 관리·구독 확인·아카이브 목록·안내 메시지·로그인 등 `static/public/templates/index.html`의 `footer`를 쓰는 모든 공개 페이지에 같은 정보를 「제공: listmonk · 소스 코드」 줄 위에 보인다. 메일과 공개 페이지는 `manager.NewBusinessFooterBlock`이 나눈 같은 줄을 쓴다(메일은 `BuildBusinessFooter`, 공개 페이지는 `tplData.BusinessFooter`). 라벨이 붙은 짧은 값(대표·사업자등록번호·전화·이메일)은 좁은 화면에서 중간에 줄이 바뀌지 않는다(메일은 `white-space:nowrap` span, 공개 페이지는 `.nowrap`). 꺼져 있으면 공개 페이지는 전과 같다. 공개 페이지 값도 재시작 뒤 반영된다.
- **수신거부 한글·영문(LST-76)**: 정보통신망법 시행령 [별표 6]은 광고 메일의 수신거부 안내문과 기술적 조치를 한글과 영문으로 적게 한다. 새 설치의 기본 캠페인 템플릿(`default.tpl`, `default-visual.tpl`, `default-visual.json`)의 수신거부 링크는 새 키 `email.unsubBilingual`(ko 「수신거부 Unsubscribe」, en 「Unsubscribe」)을 쓴다. 기존 `email.unsub`(「구독 해지」)는 반송 설정·구독 확인 메일에서도 쓰므로 바꾸지 않았다. **이미 DB에 있는 템플릿은 이미지 교체로 바뀌지 않는다** — 운영 템플릿은 관리 화면에서 따로 고친다.
- 설정은 기존 재시작 절차가 끝난 뒤 반영된다. 진행 중인 캠페인이 있으면 재시작이 지연되고 이전 설정이 계속 사용된다.

첫 포크 마이그레이션 **`v6.2.1-axm.1`**은 `settings`에 행 하나를 `ON CONFLICT DO NOTHING`으로 추가한다. 테이블·컬럼 변경은 없다. `schema.sql`에도 같은 기본값을 반영했다. 공식 v6.2.0 이미지는 이 추가 key를 무시한다.

이 변경을 포함한 릴리스 설명에는 마이그레이션 번호와 다음 절차를 적는다: **DB 백업 → 새 이미지에서 `./listmonk --upgrade --yes` → 새 이미지 기동**. 새 설치는 별도 upgrade가 필요 없다. 후속 태스크는 머지 전 유지 브랜치의 마이그레이션 번호 충돌 여부를 확인한다.

## 비주얼 캠페인 자동 추적 (LST-9)

upstream v6.2.0은 비주얼 캠페인에 기본 템플릿을 씌우지 않는다. 기본 비주얼 원본에는 `{{ TrackView }}`가 있지만, 원본을 교체하거나 직접 만든 본문에 태그가 없으면 오픈이 기록되지 않는다. 클릭도 `@TrackLink` 또는 `TrackLink`를 붙인 URL만 추적한다.

이 포크는 `internal/manager/tracking.go`에서 **수신자별 렌더링 이후** 비주얼 이메일에 추적을 기본 적용한다. DB의 `body`·`body_source`는 고치지 않으므로 기존 초안·복제본도 새 이미지에서 발송할 때 적용된다. DB 마이그레이션과 새 설정은 없다.

- 대상은 `content_type=visual`, 메신저 `email` 또는 `email-…`이다. 다른 형식과 대체 텍스트는 기존 동작을 유지한다.
- 오픈 픽셀은 마지막 `</body>` 앞, 없으면 본문 끝에 넣는다. 같은 캠페인·수신자용 픽셀이 이미 있으면 추가하지 않는다.
- `a`·`area`·`v:roundrect`의 절대 `http(s)` 링크를 기존 링크 등록·캐시·리다이렉트로 감싼다. 개인화된 URL은 렌더링된 최종 목적지를 등록한다. 이미지 `src`, 상대 URL, 앵커, `mailto:`·`tel:` 등은 변경하지 않는다.
- 현재 인스턴스의 `/link/`·`/subscription/`·`/campaign/` 경로는 제외한다(설치 경로 접두사 포함). 기존 추적 링크의 중복 래핑과 수신거부·관리·구독 확인·브라우저 보기 링크의 추적을 방지한다. 사업자정보 푸터를 붙이기 전에 처리하므로 자동 푸터의 링크는 직접 연결을 유지한다.
- HTML 전체를 재직렬화하지 않고 해당 속성 값만 바꾼다. 조건부 주석이 렌더링 결과에 남아 있으면 그 안의 Outlook 버튼 링크도 처리한다. 기존 Go 템플릿 렌더러의 주석 처리 동작은 변경하지 않는다.
- `privacy.disable_tracking=true`면 자동 처리 전체를 건너뛰고 기존 수동 추적 함수도 픽셀 없음·원래 URL 반환을 유지한다. `individual_tracking=false`면 기존 함수와 동일하게 수신자 UUID를 더미 UUID로 대체한다. 기존 공개 핸들러가 수신자 없이 캠페인 합계를 기록한다.
- 관리 미리보기의 더미 캠페인 UUID에서는 자동 추적을 건너뛰어 링크 등록·실제 통계 유입을 막는다. 실제 캠페인 UUID를 쓰는 테스트 발송과 브라우저 보기는 기존 수동 태그처럼 통계에 포함될 수 있다. 미리보기만으로 추적 성공을 판단하지 않는다.
- 링크 등록이 실패하면 기존 `trackLink`처럼 원래 목적지를 유지한다. 이미 발송된 메일의 본문이나 과거 통계를 복구하지 않는다. 이미지 로딩 차단·프록시 캐시·보안 스캐너로 오픈/클릭 수치는 실제 사람 행동과 다를 수 있다.

## 비주얼 에디터 일부 글자 서식 (LST-77)

업스트림 v6.2.0 비주얼 에디터(usewaypoint email-builder)의 Text 블록은 글 전체가 한 문자열이다. 사이드바의 Font size·Font weight는 블록 전체에만 걸리고, 일부 글자 서식은 Markdown을 켜고 `**굵게**`·`<u>`·`<span style="font-size:…">`를 손으로 써야 했다. 또 LST-3 개인화 입력칸(contenteditable)에서는 Ctrl+B/U가 칸에만 보이고 저장 때 버려졌다. 리치 텍스트 에디터(TinyMCE)는 기존 툴바에서 일부 글자의 굵게·밑줄·크기를 지원한다.

- Text 블록 Content 칸 위에 굵게·밑줄·글자 크기(12~32px, 「블록 기본 크기」로 해제)·서식 지우기. Ctrl+B/U도 같다. Ctrl+I와, 제목(Heading) 칸의 Ctrl+B/I/U는 막는다(저장하지 못하는 서식을 보여 주지 않는다).
- 저장은 `props.text` 안의 인라인 HTML: `<span style="font-size:Npx"><strong><u>…</u></strong></span>`. 업스트림 Text 렌더러(marked + insane 허용 태그)가 그대로 그리므로 **렌더러·발송기·DB·마이그레이션 변경 없음**. 롤백 이미지(axm.7)도 저장된 본문을 같게 보낸다(그 에디터로 다시 열면 칸에 태그가 글자로 보인다).
- 세 모드(`frontend/src/text-format.js`): Markdown 꺼짐(`plain`, 서식 없음) / Markdown 켜짐(`markdown`, 원문에 태그만 끼움, 링크·`**` 등 기존 문법은 원문 그대로) / 에디터가 쓴 한 줄 HTML 덩어리(`html`, `<div class="axm-text">…</div>`, 글자는 `& < >` 이스케이프, 줄바꿈은 `<br>`). Markdown이 꺼진 블록에 처음 서식을 주면 `html`로 바뀌어 `* _ #` 같은 글자가 마크다운으로 해석되지 않고, 칸에서 친 줄바꿈이 메일에도 나간다(꺼진 블록은 원래 줄바꿈이 한 줄로 붙는다). `html` 블록은 Markdown 스위치를 숨기고, 서식이 든 `markdown` 블록은 스위치를 잠근다(끄면 태그가 글자로 찍힌다). 태그는 줄바꿈을 넘지 않게 줄마다 닫고 다시 연다.
- 개인화 칩은 편집 불가 span이라 Chromium의 굵게·밑줄·크기 명령이 건너뛴다. 선택 안의 칩은 편집기가 같은 서식으로 감싸거나 서식 요소 밖으로 꺼낸다.
- 선택 없이 크기를 고르면 커서 자리에 빈 크기 span(폭 0 공백, 저장하지 않음)을 넣고, 메뉴가 닫히면 편집칸에 커서를 돌려준다.
- Markdown 모드는 이 편집기가 쓰는 태그(`<strong>`, `<u>`, `<span style="font-size:Npx">`)의 저장 형식이 정확히 일치할 때 서식으로 읽는다. 서식 안의 `<br>`는 Markdown 원문의 일부로 유지하고, `020px`처럼 표기가 다른 크기도 원문 그대로 저장한다. 감지한 코드 범위의 태그는 글자로 표시한다. 줄 머리의 목록·인용·제목 표시(`- `, `1. `, `> `, `## `)는 태그 앞에 둔다.
- Markdown에서 서식을 적용할 때 자동 링크의 전체 주소, HTML 태그와 속성, 명시적 링크의 목적지, 코드의 원문을 보존한다. 축약 참조 링크 `[표시 글자][]`의 표시 글자에 서식을 적용하면 기존 참조 키를 두 번째 괄호에 명시한다. 표에서는 셀 내용에 서식이 적용되고 파이프와 정렬 구분 줄은 유지된다.
- 같은 커서에서 이어서 입력한 글자는 한 단계로 취소한다. 커서를 옮겨 다른 위치를 편집하면 별도 단계로 기록한다.
- 캔버스에서 Markdown 블록의 개인화 토큰은 〔이름〕 대신 칩 모양 span으로 보인다(HTML 속성 안의 토큰은 그대로 〔〕).
- 시험: `frontend/tests/text-format.test.mjs`(저장 형식 왕복), `visual-text-format.cy.js`(툴바·저장·다시 열기·Mailpit 테스트 발송에서 서식·개인화·자동 추적), `TestVisualTrackingKeepsInlineFormatting`(LST-9 자동 추적이 서식 태그를 건드리지 않음).
- 메일 클라이언트: Gmail 웹은 실화면 확인(2026-11-27, 견본 메일을 받은편지함에서 열어 굵게·밑줄·크기·줄바꿈·개인화 이름 서식 확인). Outlook은 Mailpit HTML 검사(caniemail) 자료로 대신했고 실화면은 보지 않았다: `strong`·`u`·`br`·`font-size`는 경고 없음(Outlook Windows 2007~2019·Outlook.com·macOS·iOS·Android 포함). 네이버 메일은 caniemail에 자료가 없어 확인하지 못했다.

## 발송 전 추적 점검 (LST-44)

캠페인 #45는 4,804통을 보내고 열람이 0이었다. 본문에 `{{ TrackView }}`·`@TrackLink`가 없었던 탓인데, 화면에서는 「추적이 안 걸렸다」와 「아무도 안 열었다」가 구분되지 않았다. 비주얼 이메일은 위 자동 추적(LST-9)이 붙지만, 리치텍스트·HTML·Markdown·텍스트 본문과 이메일이 아닌 메신저는 지금도 태그를 직접 넣어야 한다. 이 점검은 **발송 전에** 그 상태를 보여 주고 경고한다. 발송을 막지는 않는다. DB 마이그레이션·새 설정·쿼리 변경은 없다.

### 화면

- 캠페인 편집 화면 캠페인 탭 오른쪽, 「테스트 메시지 발송」 위의 「추적 점검」 상자(`frontend/src/components/TrackingCheck.vue`). 저장된 캠페인이 편집 가능한 상태(초안·예약·일시정지)일 때만 보인다. 본문·서식·템플릿·메신저가 바뀌면 0.8초 뒤 다시 점검하며, **저장하지 않은 편집 내용**을 반영한다.
- 시작/예약 확인(캠페인 편집 화면과 **캠페인 목록**의 시작·재개·예약 단추 모두): LST-48부터 한 줄 대화상자가 아니라 「발송 전 확인 창」(아래 절)이 열리고, 추적 점검은 그 창의 점검 줄이 된다(`GET /api/campaigns/:id/preflight`의 `tracking` 필드가 `CheckTracking` 결과이고, 화면은 `trackingConfirmLines`를 그대로 쓴다). 창의 추적 점검은 발송기가 읽을 상태(시작이면 `running`, 예약이면 `scheduled`와 재시작 뒤의 `running` 둘 다)와 실제 발신 주소로 렌더링한다(LST-44의 `trackingSendState`와 같은 규칙). 편집 화면은 단추를 누르면 **먼저 저장하고**, 저장된 캠페인을 점검한 뒤 묻고, 확인하면 상태만 바꾼다 — 화면 값으로 점검하면 점검 중에 고친 값이나 서버가 저장할 때 합치는 값(사용자 정의 헤더) 때문에 실제 발송과 어긋날 수 있어서다. **취소해도 저장은 남는다**(LST-48 승인 시안). LST-44(#33, 머지됨)의 「취소하면 아무것도 저장하지 않는다」(LST-44 시안 v1)를 LST-48이 이 순서(저장 → 창)로 바꿨다. 저장 알림은 창이 닫힐 때(보내지 않았을 때) 뜬다. 점검을 못 했으면(본문 오류) 그 사실이 경고 줄로 나온다. `POST /api/campaigns/:id/tracking-check`와 편집 화면의 「추적 점검」 상자·시험 발송 알림은 그대로다.
- 테스트 메시지 발송 뒤 알림: 그 테스트가 실제로 쓰는 값(폼의 본문·템플릿·제목 등 + 저장된 캠페인 추가 정보)으로 점검해, 경고가 있으면 노란 알림에 「열람 추적 없음 · 링크 N개 클릭 추적 안 됨」을 덧붙인다.

### 판정 (`internal/manager/tracking_check.go`, `POST /api/campaigns/:id/tracking-check`)

글자 찾기가 아니라 **발송과 같은 컴파일·렌더링을 한 번 돌려** 그 결과로 판정한다. 템플릿 안의 태그, `{{ if }}` 안에 든 태그, Markdown 변환, `@TrackLink` 줄임 표기가 발송과 똑같이 반영된다. 권한은 미리보기와 같다(`campaigns:get`, 팀 리스트 범위). 요청에는 본문·서식·템플릿·메신저뿐 아니라 템플릿이 읽을 수 있는 캠페인 값(이름·제목·발신 주소·대체 텍스트·헤더·태그·캠페인 추가 정보)도 실을 수 있고, 빠진 값은 저장된 값을 쓴다. 헤더는 저장과 같은 방식으로 저장된 헤더 위에 풀어 읽는다(v6.2.0의 저장은 요청에서 빠진 헤더 키를 같은 묶음에 남긴다). `mode: "test"`면 테스트 발송처럼 헤더를 통째로 바꾼다 — `{{ if eq .Campaign.Subject … }}`처럼 본문이 캠페인 값에 따라 태그를 넣는 경우를 위해서다. 테스트 발송용이 아닌 점검은 캠페인을 **발송 엔진(next-campaigns)이 읽는 대로** 읽는다(`axm-campaign-for-send-check`): 템플릿이 없거나 지워졌으면 기본 템플릿, 첨부 ID, 그리고 리스트 목록(`.Campaign.Lists`)은 비어 있다 — 발송이 읽지 않기 때문이다. 테스트 발송용 점검은 테스트 발송처럼 미리보기 쿼리로 읽는다(리스트 있음, 템플릿 없으면 없음). 화면의 아카이브 공개·슬러그·템플릿·메타, `body_source`, 첨부도 저장처럼 반영한다. 템플릿이 읽는 `.Campaign.Attachments`도 발송처럼 채운다(본문 삽입 이미지와 첨부를 렌더링 전에). 템플릿은 캠페인 **상태**와 발신 주소도 읽을 수 있으므로, 테스트 발송용(`mode: "test"`)이 아닌 점검은 캠페인을 **실제 발송 때의 모습**으로 렌더링한다: 요청의 `status`(시작·재개 `running`, 예약 `scheduled`)와 `send_at`(빠지면 저장된 값)으로, 상태 변경 쿼리처럼 발송 시각이 있으면 `scheduled`가 된다 — 발송 엔진은 예약 캠페인을 `running`으로 바꾸기 전에 읽은 행으로 보내므로 예약 발송 메일의 `.Campaign.Status`는 `scheduled`다(실이미지 확인). 발신 도메인이 설정돼 있으면 시작하는 사람의 계정으로 정해지는 발신 주소도 같이 반영한다. 테스트 발송은 지금 상태(초안) 그대로 렌더링하되, 발신 주소·답장 주소는 테스트 발송과 같게 정한다 — 요청의 값과, 발신 도메인이 있으면 **테스트를 보내는 사람의 계정**(저장된 주소가 아니다. 여럿이 고치는 초안에서 사람마다 다르다). 저장·테스트 발송·점검이 같은 함수(`campaignSender`, `validateCampaignFields`에서 떼어 냄)로 발신 필드를 정한다. 테스트 발송용이 아닌 점검(상자·시작·목록)은 발신 도메인이 있으면 **저장된 발신 주소**를 읽는다 — 저장하면 저장한 사람의 주소로 바뀌지만, 보기만 하는 사람(읽기 권한)이나 다시 저장하지 않는 예약 캠페인은 저장된 주소로 나가기 때문이다. 초안을 시작하면 시작하는 사람의 주소가 된다(위). 편집 화면은 저장할 때마다, 그리고 저장된 상태가 바뀔 때(예약 해제) 상자를 다시 점검해 바뀐 주소를 반영한다. 화면의 답장 주소는 저장처럼 반영하고, 입력 중인 잘못된 주소는 저장이 거절해 저장된 값이 남으므로 저장된 값으로 본다.

- `TrackLink`·`TrackView` 자리에 **탐침 함수**를 넣는다(`https://axm-tracking-probe.invalid/…`). 링크를 `links` 테이블에 등록하지 않고, 실제 캠페인 UUID나 공개 추적 URL을 만들지 않으며, 아무것도 쓰지 않는다. 구독자는 미리보기와 같은 예시 구독자다.
- 발송이 렌더링 뒤에 붙이는 것(비주얼 자동 추적, 사업자정보 푸터)은 렌더링하지 않는다. 자동 추적 여부는 발송 경로와 **같은 함수**로 판정한다(`tracksVisualAutomatically`, `canTrackVisualLink`) — 점검이 발송과 어긋나지 않게 하려는 것이다. `TestCheckTrackingMatchesSend`가 점검 결과와 실제 발송 본문을 서식별로 대조한다.

| 경우 | 열람 (`view`) | 클릭 | 결과 (`state`) |
|---|---|---|---|
| 비주얼 + 메신저 `email`/`email-…` | `auto` (본문에 픽셀이 있으면 `manual`) | 절대 `http(s)` 링크 자동 | `ok` |
| 리치텍스트·HTML·Markdown, 렌더링 결과에 픽셀 있음 | `manual` | `@TrackLink`/`TrackLink` 붙은 링크만 | 안 붙은 링크가 있으면 `warn` |
| 위 서식, 픽셀 없음 | `missing` | 위와 같음 | `warn` |
| 텍스트(plain) | `unsupported` | `@TrackLink` 붙은 주소만 | 안 붙은 주소가 있으면 `warn` (열람만으로는 경고 아님) |
| 이메일이 아닌 메신저 | `n/a` | 자동 없음, `@TrackLink`만 | 안 붙은 링크가 있으면 `warn` |
| `privacy.disable_tracking=true` | `off` | 세지 않음 | `off` |

- 링크는 `a`·`area`·`v:roundrect`의 `href`(브라우저처럼 양끝 공백·제어 문자와 안의 탭·줄바꿈을 걷어 내고 — 비주얼 자동 추적도 같은 함수 `browserURL`로 그런 링크를 감싼다)(텍스트 본문은 `http(s)://` 주소)를 센다. 같은 목적지는 종류(추적됨·자동·추적 안 됨)마다 한 번만 센다 — 한 주소를 한 곳에서는 `@TrackLink`로, 다른 곳에서는 그냥 걸었다면 추적 1개·추적 안 됨 1개다. 텍스트 본문의 주소는 `HTTPS://`처럼 대문자여도 세고, 문장 부호와 짝 없는 닫는 괄호만 떼어 낸다. 수신거부·구독 관리·구독 확인·브라우저 보기 등 이 인스턴스의 `/link/`·`/subscription/`·`/campaign/` 경로, `mailto:`·`tel:`, 앵커, 상대 주소, 이미지 주소는 세지 않는다. 추적 안 되는 주소는 최대 20개까지 돌려준다.
- `privacy.individual_tracking=false`는 결과를 바꾸지 않고(`individual: false`) 화면에 「합계만 기록」 안내 줄을 더한다.
- 컴파일·렌더링이 안 되는 본문은 미리보기와 같은 400 오류다.

### 알려진 한계

- 예시 구독자 한 명 기준이다. 구독자 추가 정보에 따라 `{{ if }}`로 태그·링크가 갈리는 본문은 수신자마다 다를 수 있다.
- 대체 텍스트(alt body)의 링크와 메일 헤더는 세지 않는다.
- **이미 보낸 캠페인은 소급 판정하지 못한다.** 보낸 본문이 저장되지 않으므로 #45 같은 과거 캠페인의 「추적 0인지 반응 0인지」는 이 점검으로 가릴 수 없다.
- 이미지 차단·Apple Mail 개인정보 보호·보안 스캐너로 수치가 실제 행동과 다른 문제는 그대로다.
- 전역 설정을 바꾼 뒤 재시작 전에는 실행 중인 서버의 값으로 판정한다.
- 마지막 점검과 상태 변경 사이(수 밀리초)에 다른 탭이 저장하면 그 저장은 점검되지 않는다. 상태 변경 API에 버전 조건을 두지 않았다.
- 테스트 메일은 실제 캠페인 UUID로 나가므로 열거나 링크를 누르면 지금처럼 통계에 섞일 수 있다(LST-9).

### upstream을 따라갈 때

- `internal/manager/tracking.go`의 `trackVisualMessage`·`canTrackVisualLink` 조건을 바꾸면 점검도 같이 바뀐다(공용 함수). 템플릿 함수(`TemplateFuncs`)에 추적 함수가 늘면 `CheckTracking`의 탐침 교체 목록에도 넣는다.
- `frontend/src/views/Campaign.vue`의 `startCampaign`·`sendTest`와 오른쪽 열(`v-if`), `frontend/src/views/Campaigns.vue`의 시작·재개·예약 단추(`confirmSend`)를 건드렸다.
- `cmd/campaigns.go` `validateCampaignFields`: 발신·답장 주소 부분을 `campaignSender`로 떼어 냈다(동작 같음, 예약 헤더 오류를 먼저 본다).
- `internal/manager/manager.go` `LoadInlineImages`: 비주얼 캠페인은 템플릿 본문의 삽입 이미지를 붙이지 않는다. 비주얼은 템플릿을 쓰지 않는데, 본 발송은 템플릿이 없는 비주얼 캠페인에 기본 템플릿을 읽어 그 로고를 보이지 않는 인라인 첨부로 붙였다(테스트 발송은 붙이지 않아 둘이 달랐다).
- `cmd/campaigns.go` `sendTestMessage`: 첨부를 렌더링 **전에** 붙인다(`Manager.AttachMedia`). upstream은 첫 메시지를 큐에 넣을 때 같은 캠페인에 첨부를 붙여, 여러 명에게 보낸 테스트에서 첫 메일만 첨부 없이 렌더링됐다(`.Campaign.Attachments`를 읽는 본문이 수신자마다 달랐다). 이제 모든 테스트 메일이 본 발송처럼 렌더링된다.
- `cmd/campaigns.go` `TestCampaign`: 화면은 JSON으로 보내는데 템플릿 ID를 폼에서만 읽어, 저장 전에 고른 템플릿 대신 저장된 템플릿으로 테스트 메일이 나가던 것을 고쳤다(폼 값이 없으면 JSON의 `template_id`).

## 확정된 제품 기본값 (NEWS-30)

우선순위: **LST-2(CSV 열 맞춤)·LST-3(개인화) → LST-4(동적 리스트)**.

- 개인화는 네 형식 본문과 비주얼 Text/Heading부터 지원한다.
- 키는 영문 snake_case + 한국어 라벨, 일반 값은 문자열, 태그만 배열이다. 기존 한글·중첩 속성을 자동 마이그레이션하지 않는다. 예외: 표준 항목 `follower`는 JSON 숫자로 저장한다(LST-18, 아래 ‘표준 추가 정보 사전’).
- 한국어 화면에서는 속성을 ‘추가 정보’, 속성 키를 ‘추가 정보 항목’(좁은 칸은 ‘항목 이름’)이라고 부른다(LST-11). 가져오기·동적 리스트 조건·개인화 메뉴·구독자 편집 창이 같은 말을 쓴다. 저장되는 키와 데이터, 영어 화면의 attribute는 그대로다.
- CSV 입력 상한은 10 MiB·50,000행이다.
- userinfo/subscription overwrite는 기본 off다.

v6.2.0 importer의 UTF-8 오류·실패 복구 결함은 프론트 변경으로 근본 해결할 수 없다. 이번 초기 설정에서는 수정하지 않는다.

## 계정 발신자와 인증된 답장 주소 (LST-8)

캠페인 편집의 From을 계정 기준으로 정하고, 외부 주소는 메일함 소유 확인 후 Reply-To로 사용한다.
세 설정은 일반 설정 화면에서 편집하며 새 설치·업그레이드 기본값은 모두 비어 있다.

- `axm.sender_domains` (`[]`): 계정 이메일을 From으로 쓰는 도메인. 정확히 일치하는 도메인만 허용하며 서브도메인은 포함하지 않는다. 빈 배열이면 기능이 꺼져 upstream의 From 입력·발송 동작을 유지한다.
- `axm.default_from` (`""`): 그 외 계정과 API 사용자의 From. 비면 `app.from_email`을 쓴다. 입력한 주소는 허용 도메인에 속해야 한다. 시스템 메일의 From은 바뀌지 않는다.
- `axm.default_reply_to` (`""`): 그 외 계정이 새 캠페인을 만들 때 채우는 Reply-To. 외부 주소라면 이 기본값도 인증이 필요하다. 캠페인에서 다른 허용 주소로 바꾸거나 비울 수 있다.

기능을 켜면 생성·저장 및 초안 시작·예약 요청의 로그인 사용자로 From을 계산한다. 표시 이름은 계정 Name이다. API 요청의 `from_email`은 무시한다. 이미 실행·일시정지·완료된 캠페인의 From은 보존하며, 재개해도 바꾸지 않는다. 기존 예약 캠페인은 자동으로 주소를 이전하지 않고 원래 From으로 나가므로 필요하면 초안으로 돌려 다시 예약한다. 복제는 Reply-To를 복사하고 From은 복제한 사용자로 계산한다. 트랜잭션·알림·옵트인 확인 메일은 이 규칙의 대상이 아니다.

`reply_to`는 단일 주소(표시 이름 포함 가능) 또는 빈 값이다. 빈 값이면 헤더를 생략해 답장이 From으로 간다. 허용 도메인은 바로 사용할 수 있고 외부 주소는 `sender_addresses`에서 인증되어야 한다. 미인증 주소도 발송 날짜가 있는 초안 저장은 허용하지만 시작·예약·테스트 발송 및 예약 캠페인 수정의 발송 경로는 차단한다. 날짜 저장만으로 초안이 예약 상태가 되지는 않는다. 기능이 켜져 있으면 캠페인 사용자 지정 headers의 `From`, `Reply-To`, `Sender`, `Return-Path`(대소문자 무관)는 거부한다. 이메일 메신저에만 Reply-To 헤더를 붙인다.

인증은 전역으로 공유한다. 캠페인 편집 권한자(`campaigns:manage` / `campaigns:manage_all`)가 `/api/sender-addresses`에서 목록 조회·추가·재발송을 한다. 요청자 본인 또는 설정 관리자가 삭제할 수 있고, 예약·실행·일시정지 캠페인이 사용 중이면 409로 거부한다. 별도 관리자 승인 단계나 인증 만료는 없다. 링크는 24시간·1회용이며 DB에는 SHA-256 해시만 보관한다. 동일 주소의 재발송은 60초 간격이다. 공개 `/sender/verify/:token` GET은 화면만 열고 POST 확인 버튼을 눌러야 확정한다. 메일 스캐너의 미리 열기로 인증되지 않으며 이 경로에는 크롤러 차단을 적용하지 않는다.

마이그레이션 **`v6.2.1-axm.2`**는 LST-7의 `.1` 뒤에 실행한다. `campaigns.reply_to` 컬럼, `sender_addresses` 테이블·인덱스, 세 설정 행만 추가하며 기존 캠페인 주소는 변경하지 않는다. **DB 백업 → 새 이미지의 `./listmonk --upgrade --yes` → 새 이미지 기동** 순서다. 기능은 빈 기본값으로 꺼져 있으므로 활성화와 실제 운영 주소 입력·기본 Reply-To 인증은 배포 뒤 사람이 수행한다.

공식 `listmonk/listmonk:v6.2.0` 이미지로 업그레이드된 로컬 DB를 기동해 `/api/campaigns`가 200으로 열리는 것을 확인했다(2026-11-10). 추가 컬럼을 무시하므로 이 버전에서는 컬럼 삭제 없이 이미지 롤백이 가능하다. 공식 이미지는 이 발신 규칙과 새 Reply-To를 적용하지 않는다. 다른 빌드에서 추가 컬럼 스캔 오류가 실제로 발생한다면 백업 뒤 `ALTER TABLE campaigns DROP COLUMN reply_to`로 제거할 수 있으나 저장된 답장 주소를 잃는다. 포크로 복귀하기 전에는 백업에서 컬럼·데이터를 복원하거나 마이그레이션의 추가 SQL을 다시 적용해야 한다(기록 번호가 이미 `.2`이면 `--upgrade`만으로는 재생성되지 않는다).

운영에서는 계정 프로필 이메일을 사용자가 스스로 바꿀 수 있다는 기존 권한 범위를 수용한다. 개인 SES identity의 커스텀 MAIL FROM 미설정은 이 코드가 감지·수정하지 않으므로 주소별 수신 원문과 SES 이벤트를 확인한 뒤 사용한다. DNS·SES·Terraform·운영 설정 변경은 이 기능의 마이그레이션에 포함되지 않는다.

## 동적 리스트 (LST-4)

리스트의 구성 방식을 동적으로 만들면 `lists.axm_filter`에 버전 1 JSON 규칙을 저장한다. 기준은 전체 구독자(일반 리스트에 유효 구독이 하나 이상 있는 사람) 또는 일반 기준 리스트 1–20개이고, 1–20개 최상위 속성 조건을 AND/OR로 평가한다. 허용 연산자는 글자·태그 조건 `eq`, `contains`, `empty`, `has`와 숫자 조건 `gte`, `gt`, `lte`, `lt`, `between`이다(LST-12). SQL 입력은 없고 키·연산자·값은 검증된 JSON 데이터로 DB 함수가 평가한다. 동적 리스트는 다른 동적 리스트를 기준으로 삼을 수 없다.

구성원 ID는 저장하지 않는다. 목록·구독자 조회·카운트·캠페인 배치에서 조건을 다시 계산하므로 속성이 맞게 바뀌면 자동 포함·제외된다. 발송 중 조건이 바뀌면 이미 처리한 ID 구간의 새 일치자는 그 캠페인을 받지 않을 수 있다. 속성 조건에는 별도 인덱스가 없으므로 수백만 명 규모에는 적합하지 않다.

동적 리스트는 항상 비공개·single로 저장한다. 가져오기·구독 폼·공개 구독 페이지·구독자 추가/편집/일괄 추가의 새 대상에서 숨긴다. 캠페인·리스트 권한·구독자 필터에서는 선택할 수 있다. 기준 리스트에서는 차단자와 해지자, double-opt-in 미확인자는 제외한다. `all` 기준도 어떤 일반 리스트에도 유효 구독이 없는 사람은 포함하지 않는다.

동적 리스트 수신거부는 그 리스트의 `subscriber_lists`에 `unsubscribed` 제외 행을 기록하고, 해당 동적 리스트의 기준 일반 리스트(기준 `all`이면 모든 일반 구독 리스트)에서도 해지한다. 기존 전역 차단 선택은 그대로 동작한다. 관리자가 제외 행을 삭제하면 다음 계산부터 조건에 맞는 사람이 다시 포함될 수 있다. DB 트리거는 동적 리스트에 다른 구독 상태의 행이 들어오는 것을 조용히 거부한다.

### 숫자 조건 (LST-12)

이상(`gte`)·초과(`gt`)·이하(`lte`)·미만(`lt`)과 사이(`between`, `value` 이상 `value2` 미만)를 쓴다. `between`은 OR 연결에서도 구간을 표현하려고 둔 것이고, AND 연결에서는 이상·미만 두 조건과 결과가 같다. '같지 않음'은 넣지 않았다(숫자는 구간으로 표현되고, 글자 조건의 '같지 않음'은 값이 없는 사람을 넣을지부터 정해야 한다).

값을 숫자로 읽는 규칙은 DB 함수 `axm_to_number()` 하나다. 인원 미리보기·리스트 인원·구독자 조회·캠페인 배치가 모두 `axm_filter_match()`를 거치므로 같은 규칙을 쓴다.

- JSON 숫자는 그대로 읽는다.
- 문자열은 앞뒤 공백(스페이스·탭·줄바꿈)을 뗀 뒤, 부호·소수·두 자리 이하 지수(`1e5`, `1E+05`)가 붙은 십진수이거나 세 자리마다 쉼표를 찍은 십진수(`100,000`, `1,234.5`)일 때만 숫자로 읽는다. 64자를 넘으면 숫자가 아니다.
- 단위나 글자가 섞인 값(`100,000원`, `₩100,000`, `10만`, `50%`), 자릿수가 맞지 않는 쉼표(`1,00`, `12,34`), 전각 숫자, `NaN`·`Infinity`, 참/거짓·배열·객체는 숫자가 아니다.
- 숫자가 아니거나 값이 없는 사람은 어떤 숫자 조건에도 맞지 않는다(0으로 치지 않는다). 형변환은 형식 검사를 통과한 값에만 하므로 잘못된 값 때문에 쿼리가 실패하지 않는다.

조건 값도 같은 규칙으로 검증해 저장할 때 쉼표·지수를 푼 십진수 문자열(`"100000"`)로 정규화한다. 화면은 입력 칸에서 벗어날 때 천 단위 쉼표를 붙여 보여 주고, 한국어 화면에서는 1만 이상인 정수를 `10만`처럼 읽어 준다.

합성 구독자 40만 명(일반 리스트 2개, 구독 행 60만)에서 Postgres 17로 잰 시간이다. `.4`에서 조건 루프의 행별 커서를 없애고 구성원 함수를 `PARALLEL SAFE`로 표시했다.

| 조건 | 인원 계산만, 이전 함수 | 인원 계산만 | 인원 확인 전체(네 쿼리 동시) |
|---|---|---|---|
| 같음 1개 | 약 1.4초 | 약 0.8초 (병렬 2개: 0.3초) | 약 1.4초 (병렬 2개: 0.8초) |
| 이상 1개 | — | 약 1.5초 (0.6초) | 약 2.3초 (1.3초) |
| 사이 + 같음 | — | 약 2.4초 (0.8초) | 약 3.2초 (1.7초) |

괄호 밖은 병렬 작업자 없이, 괄호 안은 `max_parallel_workers_per_gather=2`에서 잰 값이다. 맞는 사람이 거의 없는 조건은 예시 10명을 채우려고 전체를 훑어 인원 확인이 약 2.7초 걸린다. 리스트 목록은 동적 리스트마다 인원 계산을 한 번씩 한다. 캠페인 배치는 ID 구간과 배치 크기로 잘라 읽으므로 이 시간과 무관하다.

마이그레이션 `v6.2.1-axm.4`는 `axm_to_number()`를 추가하고 `axm_filter_match()`를 교체하며 구성원 함수 두 개에 `PARALLEL SAFE`를 붙인다. 테이블·컬럼·시퀀스·데이터는 바꾸지 않으므로 백업 역할에 줄 권한도 없고, 기존 규칙(버전 1)은 그대로 유효하다. 이전 포크 이미지(`v6.2.0-axm.2` 이하)로 돌아가면 DB 함수는 남아 숫자 조건 리스트의 계산은 계속되지만, 그 이미지의 화면과 API는 숫자 조건을 만들거나 고치지 못한다.

마이그레이션 `v6.2.1-axm.3`은 `lists.axm_filter`, 네 개의 `axm_` 함수와 제외 행 보호 트리거를 추가한다. schema.sql과 멱등 마이그레이션은 함수 본문이 같다(조건 판별 함수는 `.4`의 것). 백업 뒤 `./listmonk --upgrade --yes`를 실행하고 새 이미지를 기동한다. 공식 v6.2.0 이미지로 돌아가도 트리거가 유지되며 동적 리스트의 구독 행은 제외 행뿐이므로 대상은 0명이다. 공식 이미지는 규칙을 계산하지 않는다. 동적 리스트에서 보낸 수신거부의 제외 행과 기준 해지 상태는 DB에 남는다.

## 리스트에서 N명 뽑기와 동적 리스트 제외 리스트 (LST-23)

발송 엔진, 캠페인 코드·쿼리, `axm_campaign_sends`는 바꾸지 않았다. 뽑은 명단은 **보통의 일반 리스트**이고, 캠페인은 그 리스트를 골라 지금처럼 보낸다. 마이그레이션은 **`v6.2.1-axm.7`**이다.

### 동적 리스트 규칙 버전 2
- `axm_filter`에 `"version": 2`와 `"exclude": {"lists": [ID…]}`(일반 리스트 0~20개)를 쓸 수 있다. 제외 리스트에 구독 행이 있으면(상태 무관, 수신거부 포함) 구성원에서 빠진다. 버전 2는 조건이 0개여도 되지만 조건이나 제외 리스트 중 하나는 있어야 한다. 제외 리스트는 일반 리스트만 고를 수 있고 기준 리스트와 같은 조회 권한을 요구한다.
- 버전 1 규칙은 그대로이고 결과도 같다(함수는 버전이 `2`일 때만 새 경로를 탄다). `axm_filter_members()`를 교체했다(`PARALLEL SAFE` 유지). `axm_filter_match()`는 고치지 않았고, 버전 2 규칙은 `jsonb_set`으로 버전 1로 바꿔 넘긴다.
- 제외 리스트로 쓰이는 리스트는 지울 수 없다(DB 트리거 `axm_guard_exclude_list_delete`, SQLSTATE `AX001`, API 400). 지우면 제외된 사람이 조용히 대상에 돌아와 발송되기 때문이다. 규칙에서 빼거나 동적 리스트를 먼저 지운다. **막는 것은 삭제뿐이다**: 제외 리스트에서 사람을 빼면 그 사람은 다시 발송 대상이 된다(화면의 제외 리스트 도움말 `lists.dynamic.excludeHelp`가 이를 말한다. 구독자 자체를 지우면 그 사람은 어느 쪽에도 없으니 대상이 아니다). 트리거의 메시지는 영어라 `internal/core/lists.go`·`axm_trash.go`가 `excludeInUseErr`(`axm_dynamic_lists.go`)로 동적 리스트 이름을 뽑아 `lists.dynamic.excludeInUse` 문장으로 400을 낸다(이름을 못 뽑으면 `excludeInUseAny`). 트리거·스키마는 그대로다(LST-69).

### 뽑기
- 리스트 목록의 「소량 시험용으로 일부만 뽑기」(LST-62 전 이름: 뽑아서 새 리스트 만들기. `POST /api/lists/:id/draw`, 미리보기 `.../draw/preview`, 기록 `GET /api/lists/draws`). 권한은 `lists:manage_all`(기록 조회는 원본 또는 뽑은 리스트를 볼 수 있는 사용자). 원본은 일반·동적 리스트이고, 뽑은 리스트와 보관된 리스트는 원본이 될 수 없다.
- 대상 = 원본의 지금 구성원(차단 제외, 더블 옵트인은 `confirmed`, 그 밖은 `unsubscribed` 아님, 동적은 규칙). 후보 = 대상 − 「이미 뽑힘」(같은 원본에서 뽑은 리스트에 구독 행이 있는 사람, 항상) − 「이미 받음」(발송 기록. 범위 `same_source` 기본 / `all`, 기간 전체 기본 / 최근 N일). 순서는 `hashint8(구독자ID * 1000003 + 원본ID)` 고정 시드라 미리보기와 실제가 같다. 인원은 N명 또는 대상의 %(올림). 후보가 모자라면 후보 전원, 0명이면 400이고 아무것도 만들지 않는다. 원본별 `pg_advisory_xact_lock`으로 같은 원본의 동시 뽑기는 줄 선다.
- 만든 리스트: 비공개·싱글 옵트인·`confirmed`, 원본의 태그를 물려받고 `뽑은-리스트` 태그가 붙으며 원본의 열 프리셋을 따른다. 이름 `{원본} · {날짜} · {N}명`(중복이면 ` (2)`), 설명에 뽑은 시각과 숫자. 뽑은 뒤 원본이 바뀌어도 명단은 바뀌지 않는다.
- 기록: `axm_list_draws`(원본·뽑은 리스트·설정·결과·`deleted_at`), 뽑은 리스트를 지울 때 그 리스트로 보낸 캠페인을 `axm_list_draw_campaigns`에 원본별로 남기는 트리거 `axm_keep_draw_campaigns`. 그래서 지워도 **받은 사람은 계속 제외**되고 **못 받은 사람은 다시 후보**가 된다. 단 발송 기록은 캠페인을 지우면 함께 지워지므로(`ON DELETE CASCADE`), 뽑은 리스트와 그 캠페인을 모두 지우면 받은 사람도 다시 후보가 된다.
- **조건으로 리스트에 추가는 차단된 구독자를 건너뛴다(LST-109)**: `add-subscribers-to-lists-by-query`는 `subscribers.status = 'blocklisted'`인 사람에게 구독 행을 만들지 않는다. 전에는 `axm_block_subscription`이 차단자의 행을 강제로 `unsubscribed`로 만들었고, `axm_propagate_draw_unsub`가 그것을 사람이 한 수신거부로 읽어 뽑기 원본(동적 원본이면 기준 리스트 전부)을 해지했다. 피해자는 반송으로 차단된 사람이다(`record-bounce`가 구독 행을 그대로 둠). **일괄 추가가 도는 도중 차단이 커밋되는 경우**(`core.execBulkAdd`, `internal/core/axm_draws_bulk_add.go`): 한 트랜잭션에서 대상을 2,000명씩 나눠, 조각마다 그 사람들 중 차단된 사람을 문장 전·후에 읽고(읽을 때마다 새 스냅샷), 둘이 다르면 그 조각만 `ROLLBACK TO SAVEPOINT`로 트리거가 한 일까지 되돌리고 다시 돌린다. 계속 달라지는 조각은 반으로 쪼개고(50명까지, 거기서 20번 넘으면 오류), 그래서 대상 중 누가 계속 반송 차단돼도(같은 사람들에게 보내는 캠페인) 조각 하나 몫만 다시 하고 전체 추가는 끝난다(처음 방식은 전체를 10번 다시 돌리고 포기했다. 리뷰 4회차 지적). 추가 전체는 여전히 한 커밋이다. 행 잠금(`FOR SHARE`)은 쓰지 않는다: 잠그면 관리자 차단(`blocklist-subscribers` 등 한 문장)이 추가가 끝나길 기다렸다가 오래된 스냅샷으로 새 구독 행을 놓쳐, 차단된 사람에게 `confirmed`가 남고 차단 해제 뒤 발송 대상이 된다(리뷰 지적). 마지막 읽기와 커밋 사이에 커밋되는 차단은 아직 커밋되지 않은 쓰기와 동시에 도는 다른 모든 차단처럼 새 행을 보지 못한다(upstream의 차단 문장이 가진 한계, 이 변경 전과 같음). 시험: `TestBulkAddBlockedWhileRunning`(차단을 행 트리거 앞·뒤에서 커밋, 반송·관리자 차단 각각), `TestBulkAddUnderContinuousBounces`(12,000명을 추가하는 동안 15·60ms마다 반송 차단이 계속 들어와도 끝나고 원본 해지가 없음). 트리거와 스키마는 그대로다. 감사 기록의 대상 수는 「조건에 걸린 사람 수」라 차단자를 포함한다. **다른 추가 경로(ID로 추가, 가져오기, 구독자 편집, 팀 추가, 휴지통 복원)는 LST-112(`.28`)가 트리거의 공통 규칙으로 닫았다**(아래 「차단자 행 공통 규칙」). 그 규칙 때문에 관리자 차단이 진행 중인 추가를 기다리고, 위 「차단이 추가를 기다리지 않는다」는 설명은 반송 차단에만 맞다.
- 수신거부: 트리거 `axm_propagate_draw_unsub`가 원본과 뽑은 리스트 사이에 양쪽으로 `unsubscribed`를 옮긴다(동적 원본은 기준 리스트 어디에도 유효 구독이 없을 때, 뽑은 리스트 쪽에서는 동적 리스트의 수신거부와 같은 제외 행 + 기준 리스트 해지). 수신 설정에서 뽑은 리스트만 해지해도 동적 원본의 기준 리스트가 함께 해지된다. 수신 설정에서 유지하도록 고른 기준 리스트도 포함된다(`lists.dynamic.unsubscribeHelp`). 속성 조건에서 빠진 것은 반영하지 않는다(정적 명단). 뽑기 기록이 없으면 트리거는 바로 끝난다.

### 측정 (합성 40만 명, 발송 기록 약 5.7만 행, 로컬 Postgres 17)
| 항목 | 시간 |
|---|---|
| 동적 리스트 인원, 버전 1 | 0.29초 |
| 버전 2, 조건 1 + 제외 리스트 1 | 1.0초 |
| 버전 2, 조건 없음 + 제외 리스트 1 | 0.6초 |
| 뽑기 후보 계산(미리보기) | 0.3초 |
| 후보 10만 명을 새 리스트에 넣기 | 3.1초 |
| 10만 행 일괄 수신거부, 뽑기 기록 있음 / 없음 | 8.2초 / 0.8초 |
이 값은 1,500만 행 기록으로 다시 재지 않았다(LST-19의 측정은 그대로). 뽑기 기록이 있으면 모든 수신거부 행마다 트리거가 돈다(행당 약 0.07ms).

### 운영 반영 때
- 이미지 교체 = `--upgrade` = `.7` 실행. 새 테이블 둘과 시퀀스 `axm_list_draws_id_seq`가 생긴다. 기본 권한으로 백업 역할이 읽지만 교체 뒤 「못 읽는 테이블·시퀀스 0개」를 확인하고 백업을 1회 돌린다.
- 이전 이미지(`v6.2.0-axm.4` 이하)로 되돌려도 뽑은 리스트는 보통 리스트라 그대로 보낼 수 있고 트리거도 DB에 남아 동작한다. 버전 2 동적 리스트는 DB 함수가 남아 인원 계산과 발송은 되지만 이전 화면·API는 버전 2를 열거나 고치지 못한다.
- upstream을 따라갈 때: `axm_filter_members()`는 `.3`과 `.7` 두 곳에 정의가 있고 최신은 `.7`이다. `schema.sql`의 `.7` 블록은 마이그레이션과 글자 단위로 같다(시험이 확인).

## 동적 리스트 인원 제한 (LST-101)

동적 리스트 화면(리스트 만들기·고치기)의 「인원 제한」으로 조건에 맞는 사람 중 **무작위 N명까지**만 리스트에 넣는다. 「제한 없음」(기본)은 지금과 같다. 리스트 관리(일괄 추가)·구독자 화면은 바뀌지 않았다. N은 1~1,000,000이다(`DynamicPickMax`).

- **저장하는 순간 뽑힌 사람이 고정된다.** 규칙의 `pick` 키(`{"n","seed","at","matched","picked"}`)와 표 `axm_dynamic_picks(list_id, subscriber_id)`에 둔다. 클라이언트는 `n`만 보내고 나머지는 서버가 쓴다(보낸 값은 무시). `pick` 키는 `axm_filter_match`·`axm_filter_members`가 읽지 않는다.
- **다시 계산할 때**(발송 직전·인원 확인·구독자 화면·리스트 인원) 모든 읽기가 지나는 `axm_dynamic_list_members`가 `pick`이 있으면 `axm_pinned_members`로 가서 **뽑힌 사람만** 보고, 그중 지금도 조건에 맞고 차단·해지·제외 리스트·옵트아웃에 걸리지 않은 사람만 낸다(`axm_filter_members`와 같은 판정). 빈자리는 채우지 않고 나중에 조건에 맞게 된 사람은 들어오지 않는다. `pick`이 없는 리스트는 읽는 경로가 그대로다. `axm_pinned_members`는 `SET jit = off`로 인라인되지 않게 해서 구독자 화면의 표 허용 검사(`validateQueryTables`)에 `axm_dynamic_picks`가 나타나지 않는다(사용자 SQL 조건은 이 표를 읽을 수 없다).
- **새로 뽑는 때**: 새 리스트, 인원 제한을 처음 켬, N 변경, 조건·기준 리스트·제외 리스트·일치 방식 변경, 「다시 뽑기」(`pick_redraw`). 이름·설명·태그·열 묶음·보관만 바꾼 저장은 뽑힌 사람과 `seed`·`at`을 그대로 둔다. 「제한 없음」으로 바꾸면 표의 사람을 지우고 규칙을 다시 본다. 조건에 맞는 사람이 N명보다 적으면 모두 들어가고, 나중에 늘어도 들어오지 않는다. 쓰이는 캠페인이 있어도 막지 않는다(동적 규칙을 고치는 것과 같은 성질).
- **인원 확인 = 저장될 사람.** `POST /api/lists/dynamic/preview`는 `filter.pick.n`이 있으면 `seed`(없으면 서버가 `crypto/rand`로 1~2^31-1)로 뽑아 `count`(=뽑힌 수), `matched`, `picked`, `seed`, `fingerprint`와 예시(뽑힌 사람 중 ID 순 10명, `canSampleDynamic`일 때만)를 돌려준다. 이미 저장된 리스트의 규칙·N이 그대로면 새로 뽑지 않고 `pick_state`(`n, at, matched, picked, current, blocklisted`)를 돌려준다(`redraw: true`면 새로 뽑는다). 미리보기는 트랜잭션을 잡지 않는다.
- **저장은 트랜잭션 안에서 다시 뽑아 지문과 비교한다.** `POST /api/lists`·`PUT /api/lists/:id`는 새로 뽑아야 할 때 `pick_seed`·`pick_fingerprint`(미리보기가 준 값)를 요구한다(없으면 400 `lists.dynamic.pick.needPreview`). 서버는 목록 행을 `FOR UPDATE`로 잠그고(고칠 때는 잠근 뒤의 규칙으로 「그대로/새로」를 판단한다) 같은 시드로 지금의 구성원에서 다시 뽑아 `sha256("v1|시드|N|일치 수|오름차순 ID")`를 비교한다. **다르면 409 `lists.dynamic.pick.changed`, 아무것도 바꾸지 않는다**(미리보기와 저장 사이에 조건에 맞는 사람이 바뀐 경우). 같으면 목록 행·표를 한 트랜잭션에서 쓴다. 인원 확인에서 본 사람이 곧 저장되는 사람이다.
- **뽑는 순서**: `hashint8(구독자ID * 1000003 + 시드)`로 정렬한 앞 N명(같으면 ID 순). 같은 시드·같은 대상이면 같은 사람이다(LST-23 뽑기와 같은 방식).
- **권한·경계는 그대로**: 만들기 `canMakeLists`, 고치기 목록 manage, 기준·제외 리스트 읽기(`checkDynamicBasePerm`), `ValidateDynamicBase`, 팀 태그 규칙. 새 권한은 없다. 응답에 뽑힌 사람의 ID는 없다(예시는 `canSampleDynamic`일 때만, 감사 기록은 `pick: {n, redraw, matched, picked}`만). 이 경로에는 사용자 SQL 식이 없다(JSON 규칙과 정수 바인드 인자뿐이라 괄호 규칙 대상이 아니다).
- **삭제와 저장은 순서대로**: `TrashLists`는 복사 전에 목록 행을 ID 순으로 `FOR UPDATE` 잠근다(저장도 같은 행을 잠근다). 잠그지 않으면 삭제가 규칙은 저장 전, 뽑힌 사람은 저장 후 것으로 복사해 복원한 리스트가 제한 2명에 다른 6명을 발송 대상으로 읽었다(`TestDynamicPickDeleteWaitsForSave`).
- **삭제·복원**: 표에는 외래 키가 없다(40만 명을 외래 키 아래 넣으면 행마다 검사로 10초가 걸렸다). 리스트·구독자를 지우면 문장 단위 트리거(`axm_drop_picks_of_lists`, `axm_drop_picks_of_subscribers`)가 뽑힌 행을 지운다. 휴지통은 `axm_deleted_list_picks`에 사람을 복사하고(휴지통 비우기는 `axm_drop_picks_of_trashed_lists`), 복원 때 아직 있는 구독자만 되돌린다.
- **마이그레이션 `v6.2.1-axm.26`**: 표 2개·함수 4개(`axm_pinned_members`와 트리거 함수 3)·트리거 3개와 `axm_dynamic_list_members` 재정의(발송 경로의 읽기 함수). schema.sql과 본문이 같다(`TestDynamicDBMigrationParity`). 이전 이미지(`axm.25` 이하)로 되돌려도 DB의 새 `axm_dynamic_list_members`가 남아 있어 `pick`이 있는 리스트는 뽑힌 사람만 읽는다(발송 포함). 이전 화면·API는 `pick`을 모르므로, 그 리스트를 저장하면 이름만 바꿔도 `pick`이 빠져 제한이 풀리고 발송 대상이 전원으로 늘어난다(2026-12-05 재현). 롤백 중에는 그 리스트를 저장하지 않는다. 롤백 전 인원 제한을 쓰는 리스트가 있는지 확인한다.
- **측정(합성 DB, 구독자 50만 명·조건에 맞는 44.3만 명, 컨테이너 4코어. 같은 호스트에서 다른 작업이 돌아 부하 평균이 2~11이었고 값이 흔들렸다)**: 인원 확인은 지금 2.3~2.4초, 인원 제한을 켜면 N=1,000·100,000·500,000에서 1.9~2.7초(부하가 높을 때 7초까지). 새 뽑기 저장(만들기, 3회 연속 측정): N=500,000(뽑힌 44.3만 명)에서 1.7~1.8초로 같은 때의 인원 확인 2.2~3.2초보다 짧다(저장은 예시·제외 집계 없이 뽑기와 쓰기만 한다. 쓰기 자체는 약 0.7초). N=1,000 1.1초, N=100,000 1.0초. 저장 응답은 방금 뽑힌 수를 그대로 쓰고 구성원을 다시 세지 않는다. **기존 리스트의 다시 뽑기 저장**(같은 합성 DB, N=500,000, 4코어, 3회): 확인 2.2초, 저장 2.4~2.6초. 처음 구현은 8.3~8.8초였다. 저장 전에 이전 구성원을 세는 `GetList`가 핸들러와 코어에서 두 번 돌았고(각 약 2.7초, 쓰는 설정만 필요하므로 `GetListNoCount`로 바꿨다), 뽑힌 행 44만 개를 전부 지우고 다시 쓰던 것을 새 뽑기에 없는 행만 지우고 없던 행만 쓰도록 바꿨다(`axm-pick-prune`·`axm-pick-insert`, `ON CONFLICT`는 겹치는 행 44만 개에서 4초가 들어 쓰지 않았다. 리스트 행을 `FOR UPDATE`로 잠근 저장만 이 표에 쓴다). 이름만 바꾸는 저장은 응답에서 구성원을 세므로 뽑힌 사람 읽기 비용을 낸다(1,000명 0.3초, 100,000명 1.5초, 44.3만 명 약 7초). 뽑힌 사람 읽기: 1,000명 0.02초, 100,000명 0.9초, 44.3만 명 3.4~9초(부하 따라), 발송 배치(1,000명 단위) 0.03초.
- **인원 확인의 3초 기준과 제외 집계 질의 개선(LST-101, 이강주 결정으로 이번 범위에 포함)**: 인원 확인은 제외 집계(`axm-preview-dynamic-excluded`)와 뽑기(또는 개수 세기)를 병렬로 돌리므로 시간은 둘 중 느린 쪽이다. 제외 집계는 조건에 맞는 구독자마다 EXISTS 3개(저장된 리스트는 4개)를 되물어 50만 명 규모에서 3.1~4.4초(병렬 작업자 0)가 걸렸다. 이를 기준 리스트 구독·유효 구독·해지 행·제외 리스트 구독을 각각 한 번 읽어 조인하는 형태로 바꿨다(결과 열은 같다: 이전 질의를 시험 상수로 남기고 여러 모양의 규칙·상태 조합에서 네 값이 같음을 `TestDynamicDBExcludedCountsMatchPerSubscriberForm`이 확인한다). 같은 DB 병렬 작업자 0에서 1.7~1.8초. 오늘의 「인원 확인」(제한 없는 동적 리스트)도 같은 질의를 쓰므로 함께 빨라진다. 인원 확인(합성 50만 명·44.3만 명 일치, N=500,000, 질의를 병렬로 돌리는 4코어, 부하 평균 1.6): 새 리스트 2.0~2.2초, 저장된 리스트의 다시 뽑기 2.2~2.4초, 제한 없는 확인 1.9~2.1초. 약한 환경(컨테이너 2코어, `max_parallel_workers_per_gather=0`, 부하 평균 4): 새 리스트 2.4~3.0초, 저장된 리스트의 다시 뽑기 3.0~3.1초, 제한 없는 확인 2.5~3.1초. 인원 확인 요청은 리스트가 동적인지만 묻고 리스트를 읽지 않는다(`GetList`는 뽑힌 구성원을 세어 40만 명에서 약 2.7초가 더 들었다). 제외 리스트 ID는 정수 열의 범위(10자리)까지 센다. 남은 시간은 뽑기·개수 세기 질의이고, 저장된 리스트는 해지 확인(`axm_filter_members`, 발송 경로와 공유)이 더해져 약 0.5초 더 든다.

## 캠페인 반응으로 리스트 만들기 (LST-33)

캠페인 목록의 행 동작이나 캠페인 분석에서 캠페인 하나를 골라 **반응한·안 한 사람으로 리스트 만들기**(LST-62 전 이름: 반응으로 리스트 만들기)를 연다. 발송을 마친 원본 캠페인에서는 글자 단추 「클릭 안 한 사람에게 다시 보내기」로 같은 창을 연다(아래 LST-47·LST-62). 완료, 발송 중, 일시정지, 취소 상태의 캠페인을 쓸 수 있다. **받음**은 `axm_campaign_sends`에서 메신저가 접수한 메시지의 구독자를 뜻한다. 열람(`campaign_views`)과 클릭(`link_clicks`)은 각각 상관없음, 함, 안 함으로 고르고 두 조건을 모두 적용한다. 두 축 모두 상관없음이면 받은 사람 전체를 확인한다.

- 원장이 비어 있으면 인원 확인과 만들기가 잠긴다. 2026-11-13 이전 기록은 소급하지 않았다. 뽑기 창의 「이미 받은 사람 제외」 상자가 이 날짜와 「기록을 지우면 그 기록도 없어진다」를 글로 말하고(`lists.draw.ledgerNote`), 인원 확인에서 「이미 받음」이 0명이면 표 아래에 한 번 더 말한다(`lists.draw.receivedZero`, LST-69). 날짜는 문구 안의 글자다(서버에서 `min(sent_at)`을 읽지 않는다). 개인별 열람 또는 클릭 기록이 0명이거나 개인별 추적이 꺼져 있으면 해당 조건 축을 잠근다. 이미지 차단, Apple Mail 개인정보 보호, 보안 스캐너 때문에 열람 기록과 실제 열람은 차이가 날 수 있다.
- 현재 차단된 사람, 캠페인 리스트에서 해지한 사람, 해지되지 않은 일반 리스트 구독이 하나도 없는 사람을 순서대로 제외한다. 동적 캠페인 리스트에 저장된 해지 행도 포함한다. `disabled` 구독자는 기존 캠페인 대상 규칙대로 다른 제외 조건을 적용한다.
- 리스트 생성, 캠페인 조회, 캠페인 분석 권한을 확인한다. `subscribers:get_all`이 없으면 현재 조회 가능한 리스트에 구독 행이 있는 사람으로 좁힌다. 이름과 이메일을 가린 미리보기는 해당 범위에서 ID 순으로 최대 10명까지 보여 준다.
- 새 리스트는 비공개·싱글 옵트인·활성 상태로 만들고 구성원을 `confirmed`로 넣는다. `반응-리스트` 태그 및 팀 태그를 적용한다. 팀원은 자기 팀으로 고정되고, 관리자는 캠페인 리스트의 팀을 따르거나 팀 또는 **팀 없음**을 명시한다. 가장 먼저 연결한 남아 있는 캠페인 리스트의 열 프리셋을 사용한다.
- 만들 때 현재 조건과 제외 사유를 한 DB 스냅샷에서 다시 계산한다. 대상이 0명이면 리스트를 만들지 않는다. 발송 중인 캠페인은 계산 시점까지 기록된 접수만 포함한다. 리스트 설명과 감사 기록(`list.create`의 `made_from_campaign`)에 출처와 조건, 인원을 남긴다.

API는 `POST /api/campaigns/:id/reaction-list/preview`와 `POST /api/campaigns/:id/reaction-list`다. 쿼리는 `queries/axm_reaction_lists.sql`에 있으며 집계·표본·삽입에 같은 후보 조건을 사용한다. 기존 색인을 사용하고 마이그레이션을 추가하지 않았다. Upstream 갱신 시 `cmd/handlers.go`의 라우트 두 개와 `Campaigns.vue`, `CampaignAnalytics.vue`의 진입점을 확인한다.

로컬 PostgreSQL 17.7에서 구독자 40만 명, 대상 캠페인 원장 40만 행, 다른 캠페인 원장 240만 행, 열람 약 4만 행(중복 포함), 클릭 약 2천 행으로 `EXPLAIN (ANALYZE, BUFFERS)`를 실행했다. 미리보기 시간은 추적 상태·집계·가린 표본 조회의 합이며, 만들기 시간은 재집계·삽입·커밋을 포함한다.

| 동작 | 시간 |
| --- | ---: |
| 추적 상태 | 0.06초 |
| 받음 미리보기 | 1.18초 |
| 열람함 AND 클릭 안 함 미리보기 | 0.64초 |
| 팀원 범위 · 받음 미리보기 | 1.33초 |
| 팀원 범위 · 열람함 AND 클릭 안 함 미리보기 | 0.79초 |
| 차단·해지 제외 후 393,306명 만들기 | 25.18초 |
| 전원 구독 중인 별도 캠페인 400,000명 만들기 | 27.14초 |

## 미응답자 후속 메일 (LST-47)

**반응한·안 한 사람으로 리스트 만들기**(LST-33) 창에서 인원을 확인한 뒤 **「이 사람들에게 보낼 후속 메일 초안도 만들기 (원본 캠페인 내용을 복제)」**를 켜면, 같은 요청 안에서 ① 비공개 반응 리스트 ② 원본 캠페인을 복제한 **초안 캠페인**(리스트는 새 리스트 하나) ③ 부모–후속 연결 행을 한 트랜잭션으로 만든다. 끄면 LST-33 그대로 리스트만 만들고 아래의 다시 확인·해지 전파는 적용되지 않는다. 새 아이콘·새 화면은 없다. 자동 예약·자동 발송도 없고, 담당자가 초안을 열어 기존 화면으로 직접 1회 예약(또는 즉시 발송)한다. 「회신 없음」 조건은 회신 집계가 정해질 때까지 넣지 않았다.

### 규칙
- 부모는 상태 `finished`인 일반(regular) 캠페인만 된다(수신 동의 확인 캠페인에는 체크가 보이지 않고 요청도 400이다). 후속 캠페인에는 다시 후속을 만들 수 없다(400). 부모 하나에 후속은 하나다. `axm_campaign_followups.parent_campaign_id`가 유일 키라 동시에 두 번 눌러도 하나만 만들어지고 나머지는 전체 롤백 후 409다. 후속 초안을 지우면 연결도 지워져 다시 만들 수 있고, 부모를 지우면 연결만 사라지며 후속은 보통 캠페인으로 남는다. 연결은 후속 리스트를 `list_uuid`로 가리킨다(외래 키 없음). 리스트를 지워도 연결은 남고, 휴지통에서 복원하면 같은 UUID라 다시 그 리스트를 가리킨다.
- 조건은 LST-33의 열람·클릭 상관없음/함/안 함 조합을 그대로 쓴다(두 축 모두 상관없음도 막지 않는다). 조건은 `condition`(JSONB)에, 만들 때의 받음·조건 일치·제외·대상 수는 `counts`에 저장한다.
- 복제하는 것: 제목, 보내는 주소, 답장 주소, 콘텐츠 유형, 메신저, 템플릿, 본문·본문 원본, 대체 본문, 헤더, 미디어, 보관함 여부·템플릿·메타, 태그(+ `후속`). 복제하지 않는 것: 예약 시각(없음), 예약 시간대(`axm_send_tz` 하나만 — 나머지 추가 정보(`attribs`)는 본문이 읽을 수 있어 그대로 복제한다), 보관함 슬러그(유일해야 함), 최근 발송 제외 규칙(꺼짐). 보관함 템플릿은 부모의 값을 그대로 둔다. 상태는 `draft`다. 복제본은 편집기에서 복제할 때와 같은 검증(`validateCampaignFields`)을 지난다. 이름 기본값은 `<부모 이름> 후속`. 그래서 보내는 주소가 자리표시자 도메인(`example.*`, `.invalid`, `.test` 등)이거나 보내는 주소 목록에 없으면 편집기에서 저장할 때처럼 400으로 거절된다.
- 권한: 반응 리스트와 같은 권한(리스트 만들기, 캠페인 조회·분석)에 더해 `campaigns:manage` 또는 `campaigns:manage_all`과 그 캠페인의 관리 권한이 있어야 체크가 보이고 요청이 받아들여진다(없으면 403, 체크 없이 리스트만 만드는 것은 그대로 된다).
- 감사 기록: `list.create`의 detail에 `followup_campaign`, 그리고 새 동작 `campaign.followup`(대상=후속 캠페인, detail에 부모·리스트·조건·수치). 이름·이메일은 남기지 않는다.

### API
- `POST /api/campaigns/:id/reaction-list/preview`의 응답에 `followup`(제안 가능 여부 `available`, 안 되는 이유 `reason`, 이미 있으면 `existing`, 마지막 발송 뒤 일수 `days_since`, 경고 일수 `warn_days`, 기본 이름)이 더해졌다.
- `POST /api/campaigns/:id/reaction-list`는 본문에 `followup: true`, `followup_name`을 받을 수 있고 응답에 `followup`(id, name, status)이 더해진다.
- `GET /api/campaigns/:id/followup`(캠페인 조회 권한): 이 캠페인이 부모인지 후속인지(`role`), 상대 캠페인, 조건, 만들 때 수치, 다시 확인 누계(`recheck`), 후속 리스트와 현재 인원, 대상 리스트가 후속 리스트 하나가 아니면 `lists_changed`, 시작 전(초안·예약)이면 「지금 다시 확인하면 빠질 사람」(`pending`, 읽기만), 후속의 예약 시각(`followup_send_at`), 원본의 마지막 발송 시각과 지난 일수(`parent_last_sent_at`, `days_since`).

### 발송 직전 판정 (전용 경로: `cmd/manager_store.go` `NextSubscribers`의 후속 분기, `core.ClaimFollowupBatch`)
**일반 캠페인의 발송 경로(`next-campaigns`, `next-campaign-subscribers`·`-dynamic`, `NextCampaigns`, 일시정지·재개·완료 판정, `UpdateCampaign`)는 `axm/v6.2` 그대로다.** 후속 캠페인만 수신자 배치를 읽을 때 전용 경로를 탄다(어느 캠페인이 후속인지는 캠페인마다 한 번 조회해 기억한다).
- **판정은 보내기 직전에 한 번, 한 트랜잭션에서.** 발송기가 원래 쿼리로 배치를 읽으면 `core.ClaimFollowupBatch`가 한 트랜잭션에서 ① 원본에 대한 advisory 잠금(4747, 원본 id)을 배타로 잡고 — 지금 쓰이는 원본의 반응·발송 기록(트리거가 공유로 잡는다)이 커밋되기를 기다린다 — ② 배치 사람들의 원본 발송 기록을 수신자 사본에 더하고 ③ 배치 사람마다 판결을 낸다 — 지금도 캠페인의 리스트로 받는 사람인지(구독·차단; 아니면 사유 5 또는 1)와 `axm_followup_judge`의 사유 — 빠질 사람과 사유를 `axm_campaign_followup_holds`에 적고(보낼 사람의 지난 기록은 지운다) ④ 판결이 0인 사람만 보낸다(판결이 없는 사람, 예컨대 그 사이 지워진 사람도 보내지 않는다). 발송기는 그 사람들을 뺀 배치를 쓰고, 배치가 모두 빠질 사람이면 그 뒤를 이어 읽는다(위치는 늘 앞으로 간다). 그 트랜잭션 전에 커밋된 열람·해지·발송 기록은 모두 보이고, 뒤에 커밋된 것은 보내기로 정한 뒤의 일이다. 그래서 「읽은 뒤 다른 트랜잭션이 바꾸는」 경우(미리 한 확인, 트리거의 보류 시점, 배치를 읽은 뒤 커밋된 보류)가 구조적으로 생기지 않는다.
- **판정(`axm_followup_judge`)**: 사유 0 보냄, 1 차단, 2 원본 리스트 해지, 4 반응을 볼 수 없음, -1 조건 깨짐. 판정하는 사람은 후속 리스트(캠페인에 붙어 있는 정적 리스트)의 구독자 중 원본을 받은 사람(`axm_campaign_followup_members` — 초안을 만들 때의 원본 발송 기록과 대상(`made_for`), 그 뒤 늦게 쓰인 원본 발송 기록은 트리거 `axm_followup_recipients`와 판정 트랜잭션이 더한다)이고, 이미 후속을 받은 사람과 캠페인의 다른 리스트(손으로 더한 뉴스레터·동적 리스트)로도 받는 사람은 판정하지 않는다. 손으로 넣은 원본 비수신자도 판정하지 않는다.
- **반응은 지워질 수 있는 기록 하나에 기대지 않는다.** 후속이 따로 남긴 반응(`axm_campaign_followup_reactions`: 초안을 만들 때·커밋 직후 지금 기록된 열람·클릭을 옮기고, 그 뒤는 열람·클릭 행 INSERT와 원본 발송 기록의 `opened_at`·`clicked_at` 첫 기록 때 트리거 `axm_followup_reaction`이 남긴다)이나, 아직 남은 열람·클릭 행·원본 발송 기록의 시각 중 하나라도 있으면 반응한 것으로 본다. 초안을 만드는 트랜잭션도 커밋 직전 같은 잠금을 배타로 잡아, 만드는 동안 기록 중이던 반응을 커밋 직후의 복사가 가져간다. 「함」 조건은 초안을 만든 대상에게는 만들 때 맞았으므로 맞는 것으로 보고, 그 밖의 원본 수신자는 반응 기록이 있어야 맞는다. 개인별 열람·클릭이 기록되지 않는 동안(개인별 추적 꺼짐·추적 끄기, 앱 설정)이나 원본 발송 뒤 그런 때가 있었으면(`axm_tracking_off`: 앱이 추적이 꺼진 채 시작하거나 그렇게 초안을 만들 때 시작, 켜진 채 시작하면 끝) 「안 함」 조건 대상 전원을 사유 4로 뺀다.
- **보내기로 한 결정을 남긴다 (`axm_campaign_followup_claims`).** 판정이 보낼 사람을 메시지를 큐에 넣기 전에 이 표에 적고, 그 사람의 발송 기록이 써지면 `sent`를 켠다(`axm_followup_recipients` 트리거). 이미 결정했고 `sent`인 사람은 다시 판정하지 않는다(두 번 보내지 않는다). 다시 판정해 빠지면 결정을 거둔다. 행에는 구독자 번호만 있고 구독자를 참조하지 않는다: 받은 뒤 개인정보를 지워도(구독자·발송 기록이 지워져도) 결정과 `sent`는 남아 보낼 수가 맞다.
- **후속의 `to_send`는 보낼 생각인 사람 수다.**
  - 발송 시작(`next-campaigns`가 `max_subscriber_id`를 쓰는 갱신, 처음과 재개 때마다): 트리거 `axm_followup_recount`가 함수 `axm_followup_to_send` 한 문장으로 센다 — 결정한 사람 ∪ 지금 리스트로 받는 사람 중 빠지지 않은 사람. 바깥 쿼리의 수를 고치지 않으므로 두 시점이 섞이지 않는다.
  - 집어 들 때(발송기가 자기 발송 기록을 다 쓴 뒤, `GetCampaignSentIDs` → `core.PickUpFollowup`): 체크포인트 위의 결정 중 `sent`가 아닌 것(일시정지·중단이 큐의 메시지를 버렸다)을 거두고 같은 함수로 다시 센다. 그 사람이 아직 받을 사람이면 다시 읽혀 판정된다.
  - 보내는 동안: 새로 빠진 사람을 빼고 다시 보내게 된 사람을 더한다(결정한 수 밑으로는 내려가지 않는다).
  - 끝날 때: 트리거 `axm_followup_finished`가 결정한 사람 수로 맞춘다. 받은 뒤 해지해도, 발송 기록이 늦게 써져도 그대로이고, 메일 서버가 거절한 메시지는 보낼 수에 남는다(보낸 수 < 보낼 수).
  - 감사 기록 수는 보류 행이 새로 생길 때만 센다(같은 사람을 다시 읽어 판정해도 다시 세지 않는다).
- **구독은 바꾸지 않는다.** 빠진 사람은 보류 기록에만 남고, 명시적 해지·가져오기·뽑기 리스트 해지 전파와 서로 영향을 주지 않는다.
- 배치마다 새로 빠진 사람이 있으면 감사 기록 `campaign.followup_check` 한 행(사용자 system, 대상 후속 캠페인, count=그 배치에서 새로 빠진 수, detail에 원본 id·이름과 사유별 수, 판정 횟수 `check`; 사람과 주소는 남기지 않는다)을 같은 트랜잭션에 남긴다. 지금까지 빠진 사람의 사유별 수(열람·클릭, 원본 리스트 해지, 차단, 반응 불명, 후속 리스트 해지)와 판정 횟수는 `recheck`·`rechecked_at`에 남아 편집 화면 띠의 「빠진 사람」으로 보인다. 감사 화면의 캠페인 동작 거르기에 `campaign.followup`·`campaign.followup_check`가 있다.
- 시작 전에는 판정하지 않는다. 편집 화면 띠의 「지금 기준으로 빠질 사람」과 발송 전 확인 창(LST-48)의 받는 인원은 같은 판정을 읽기만 해 계산한다(확인 창은 후속이면 빠질 사람을 받는 인원에서 빼, 전원이 빠질 후속은 「받는 사람 0명」으로 막힌다). 표본에는 빠질 사람이 섞일 수 있다.
- 리스트에 보낼 사람이 아무도 없는 후속(전원 해지 등)은 발송기가 시작하지 않으므로(`next-campaigns` 원래 동작), 수신자를 읽으려다 캠페인이 `running`이 아니면 후속에 한해 「예약 시각이 됐고 보낼 사람이 없는」 경우 `finished`로 끝낸다(`axm-followup-finish-empty`, 행을 다시 읽어 그 사이 늦춰진 예약은 그대로). 
- **두 번 보내지 않는다 (F82).** 발송기는 집어 들 때 체크포인트 위에서 이미 받은 사람을 빼는데, 일반 캠페인은 발송 기록으로 안다. 후속은 거기에 결정 표의 `sent`인 사람을 더한다(`GetCampaignSentIDs` → `axm-followup-sent-ids`). 그래서 일시정지 중 발송 기록이 만료되거나(보존 기간) 지워져도 재개 때 이미 받은 사람에게 다시 보내지 않는다. 결정 표는 만료되지 않고, 원본이 지워져도(후속이 일반 캠페인이 되어도) 남는다 — 후속 캠페인 자체를 참조하며 그 캠페인과 함께만 지워진다. 재개 확인 창의 「남은 수」도 같은 결정으로 이미 받은 사람을 뺀다(`axm-preflight-audience`). 시험 `TestFollowupResumedAfterTheSendRecordExpiredSendsNobodyTwice`(실제 발송기, 고치기 전 코드에서는 실패).
- 알려진 한계(F81, 이강주 결정 11/24로 고치지 않음): 개인정보 삭제가 발송과 겹치면 완료 화면의 「보낼 수」가 실제보다 1 적게 보일 수 있다. 표시만 그렇고, 누구에게 보내는지(판정·중복 없음)는 정확하다.
- 알려진 한계(일반 경로 원래 동작): 발송 시작 조회와 일시정지·예약 취소가 겹치면 상태가 덮어써질 수 있다(리뷰 F68·F69, 기준 브랜치에도 있음). 후속도 같다. 덮어써져 보내더라도 사람마다의 판정은 보내기 직전에 한다.
- 설계 이력: 리스트 행을 지우거나 해지로 바꾸는 방식, 시작 전 확인과 판(version)·즉시 보류 트리거·배치 재판정을 겹친 방식은 리뷰에서 「읽은 뒤 다른 트랜잭션이 바꾸는」 경우와 일반 발송 경로 회귀(F66)를 계속 남겨, 이강주 님 결정(11/23)으로 일반 경로를 되돌리고 발송 직전 한 번 판정하는 전용 경로로 다시 짰다.

- 반응 리스트(LST-33)의 후보도 열람·클릭을 원본 발송 기록의 `opened_at`·`clicked_at`으로 함께 본다(`axm-reaction-candidates`): 통계를 정리해 열람 행이 없어도 발송 기록에 열람이 남은 사람은 「열람 안 함」에 들지 않는다.

### 수신거부 전파 (`queries/subscribers.sql` `unsubscribe-by-campaign`)
후속 캠페인의 수신거부는 후속 리스트와 **부모 캠페인의 리스트**를 함께 해지한다(부모의 동적 리스트는 해지 행을 저장한다). 쿼리의 `campLists`에 「이 캠페인이 후속이면 부모 캠페인의 리스트」를 더했고, 후속이 아닌 캠페인의 결과는 그대로다. 이 포크의 공개 수신거부 페이지는 일반 수신거부(링크·버튼·원클릭 헤더)를 **전사 차단**으로 처리하므로(LST-24, `unsubscribeBlocklists`) 지금 경로에서는 `unsubscribe-by-campaign`이 항상 차단 모드(`$3 = TRUE`)로 불려 후속 메일의 수신거부가 부모 리스트까지 포함한 모든 구독을 이미 해지한다. 리스트별 해지(`$3 = FALSE`)가 다시 쓰이게 되면 이 변경이 부모 리스트를 덮는다(DB 시험으로 확인). 관리자가 후속 리스트에서 손으로 해지시킨 경우는 전파되지 않는다. 설정 화면의 환경설정(manage)으로 부모의 공개 리스트에서 직접 해지한 사람은 발송 직전 판정에서 후속 발송에서 빠진다(`opted_out`).

### 화면
- `CampaignReactionList.vue`: 인원 확인 뒤(대상 1명 이상) 리스트 이름 아래에 체크. 켰을 때만 3일 미만 경고(막지 않음, `warn_days` 상수 3), 초안 이름, 「예약한 뒤 발송이 시작될 때 다시 확인」 안내. 이미 후속이 있으면 체크 자리에 「후속 #id 열기」. 완료 화면은 후속 초안 정보와 「후속 초안 열기」(체크를 켰을 때는 「캠페인 만들기」 대신).
- `CampaignFollowupBanner.vue`(`Campaign.vue` 머리 아래): 후속이면 부모 링크·조건·대상 리스트 인원·시작 전이면 빠질 사람 수(0명이어도 표시)·빠진 수·`lists_changed` 경고, 부모면 「후속 #id」 링크. 캠페인을 저장하면(`updatedAt`) 띠가 다시 읽는다. 후속 캠페인이면 최근 발송 제외 패널 아래에 「원본의 발송은 후속의 전제라 제외 인원으로 잡힌다」 한 줄이 있다. 반응 리스트 창은 이미 있는 후속의 상태·조건·대상 인원을 이번 확인이 0명이어도 보여 준다.

### 측정 (로컬 Postgres 17.7, 합성 데이터)
구독자 40만 명이 모두 한 리스트에 있고, 부모 캠페인의 발송 원장이 40만 행, 열람 4만 행, 클릭 2천 행일 때(`~/.herdr-projects/reports/listmonk/47/size47-output.txt`):

| 동작 | 시간 |
| --- | ---: |
| 추적 상태 | 0.13초 |
| 인원 확인 · 열람 안 함(36만 명) | 1.60초 |
| 인원 확인 · 열람함 AND 클릭 안 함 | 0.83초 |
| 리스트 + 후속 초안 만들기(36만 명) | 26.4초 (LST-33 리스트만 만들 때 25~27초와 같다; 원본 수신자·대상 기록 `axm_campaign_followup_members` INSERT(원본 발송 수만큼)와 반응 사본이 더해진 지금 판은 다시 재지 않았다) |
| `GET /api/campaigns/:id/followup`(시작 전, 「지금 빠질 사람」 계산 포함) | 2.5~3.0초 |

발송 직전 판정은 배치(최대 배치 크기 명)마다 한 트랜잭션이고 배치 사람들만 판정한다. 크기 측정은 이 구조로 다시 하지 않았다. 편집 화면의 띠는 후속이 시작 전(초안·예약)일 때만 「지금 빠질 사람」을 계산하므로, 그 화면을 열 때 후속 리스트 전체를 판정하는 조회가 한 번 돈다(리뷰 측정 약 8초, 40만 명; 화면 자체는 기다리지 않고 띠만 늦게 나타난다).

### 운영 반영 때
- 마이그레이션 `v6.2.1-axm.17`가 **새 테이블 6개**(연결 `axm_campaign_followups` 9열·인덱스 PK와 유일 키, 빠진 사람 `axm_campaign_followup_holds`, 원본 수신자·대상 `axm_campaign_followup_members`, 반응 `axm_campaign_followup_reactions`, 추적이 꺼진 때 `axm_tracking_off`, 보내기로 한 결정 `axm_campaign_followup_claims`), 함수 6개(`axm_followup_reaches_otherwise`, `axm_followup_judge`, `axm_followup_reaction`, `axm_followup_recipients`, `axm_followup_to_send`, `axm_followup_recount`), 트리거 6개(`axm_followup_recount`·`axm_followup_finished` — 후속의 발송 시작과 끝에 to_send를 센다, `axm_followup_reaction_view` — campaign_views INSERT, `axm_followup_reaction_click` — link_clicks INSERT, `axm_followup_reaction_send` — axm_campaign_sends의 열람·클릭 시각 UPDATE, `axm_followup_recipients` — axm_campaign_sends 문장 단위 INSERT)를 만든다. 시퀀스 없음. 열람·클릭·발송 기록 트리거는 모든 캠페인의 기록마다 원본 잠금(공유)과 유일 키 조회 한 번을 더한다. 운영 백업 역할은 기본 권한으로 읽지만, 교체 뒤 못 읽는 테이블·시퀀스 0개를 확인하고 백업을 1회 돌린다.
- **이전 이미지(지금 운영 중인 axm.8 이하)로 되돌리기 전에 예약된 후속 캠페인이 있으면 초안으로 내린다.** 이전 이미지는 테이블을 읽지 않으므로 그 동안 발송 직전 판정이 동작하지 않아, 예약 시각이 오면 후속이 판정 없이 나간다(그 사이 원본을 열람·해지한 사람에게도 간다). 후속 메일의 일반 수신거부는 이전 이미지에서도 전사 차단이라 부모 리스트까지 해지된다. `.17`의 트리거 6개는 되돌려도 DB에 남아 계속 돈다. 그중 4개(campaign_views, link_clicks, axm_campaign_sends 2개)는 후속 테이블에만 쓰므로 이전 이미지의 동작을 바꾸지 않는다. **campaigns의 2개(`axm_followup_recount`, `axm_followup_finished`)는 후속 캠페인의 `to_send`를 덮어쓴다**: 이전 이미지는 결정 표를 쓰지 않으므로, 되돌린 뒤 보낸 후속은 끝날 때 「보낸 수 / 0」이 된다(일반 캠페인은 바뀌지 않는다). 되돌릴 때 이 둘을 지운다:
  ```sql
  DROP TRIGGER IF EXISTS axm_followup_recount ON campaigns;
  DROP TRIGGER IF EXISTS axm_followup_finished ON campaigns;
  ```
  다시 `.17` 이후 이미지로 올리면 마이그레이션이 다시 만들지 않으므로(이미 적용됨) 같은 블록의 두 `CREATE TRIGGER`를 손으로 다시 실행한다(schema.sql의 「AXM campaign follow-ups」 블록).
- 후속 캠페인이 하나도 없는 동안에는 일반 발송 경로가 기준 브랜치와 같다. 더해지는 일은 캠페인마다 발송 시작 때 「후속인가」 조회 한 번, 캠페인이 `running`이 아닐 때 수신자 읽기에서 조회 한 번, 열람·클릭·발송 기록 트리거의 잠금·조회다.

### upstream을 따라갈 때
`cmd/manager_store.go`의 `NextSubscribers`(후속 분기와 수신자가 없는 후속 끝내기), `queries/subscribers.sql`의 `unsubscribe-by-campaign`(`campLists` 정의), `queries/campaigns.sql`의 `create-campaign` 인자 순서(`internal/core/axm_followups.go`가 같은 순서로 부른다), `cmd/handlers.go`의 라우트 한 줄을 확인한다. 발송 배치 쿼리(`next-campaign-subscribers`·`-dynamic`)의 인자나 결과 모양이 바뀌면 후속 분기가 같은 쿼리를 쓰므로 함께 본다.

### 후속 메일 입구와 뽑기 이름 (LST-62)
화면의 말과 입구만 바꿨다. 서버·DB·API는 그대로다.
- **입구**. 발송을 마친 원본 캠페인은 목록·편집·분석에서 글자 단추 「클릭 안 한 사람에게 다시 보내기」가 나온다. 목록의 `data-cy="btn-campaign-reaction"`과 동작 칸 폭 약 215px(width 195 + 안쪽 여백)을 유지한다. 편집 화면 단추(`btn-campaign-followup`)는 머리 오른쪽에 있다. 발송이 끝난 후속·수신 동의 확인 캠페인과 발송 중·일시정지·취소 캠페인은 목록 아이콘과 분석 단추에서 「반응한·안 한 사람으로 리스트 만들기」를 연다. 입구를 쓰려면 분석 조회, 캠페인 조회(`campaigns:get` 또는 `campaigns:get_all`), 리스트 만들기 권한이 필요하다.
- **창의 시작 상태**: 새 입구로 열면(prop `preset="followup"`) 제목이 입구 이름이고 클릭 조건이 「클릭 안 함」, 후속 초안 체크박스가 켜진 채다. 클릭 기록이 없는 캠페인은 열람 「안 함」으로 물러나고 그것도 잠겼으면 「상관없음」이다. 조건은 창에서 바꿀 수 있다. 반응 리스트 입구로 열면 두 축 모두 「상관없음」이다.
- **뽑기**: 이름 「소량 시험용으로 일부만 뽑기」, 창 제목 아래에 목적 한 줄(`data-cy="draw-purpose"`). 리스트 목록 상단 링크 순서는 뽑은 리스트만 보기 · 보관됨 · 휴지통 · 팀 없는 리스트.
- 「최근에 받은 사람 제외」 토글(LST-34·46)의 이름은 바꾸지 않았다. 켜도 발송에서 빠지지 않는 동작은 그대로이며, 실제로 빼게 만드는 일은 별도 태스크다.

## 팀 태그와 팀 역할, 전사 수신거부 (LST-24)

> 팀별 SES 테넌트 헤더는 발송 엔진·메신저를 바꾼다. 아래 「발송 엔진·캠페인 코드를 바꾸지 않았다」는 이 절(LST-24)의 범위이고, LST-108 은 「팀별 SES 테넌트 헤더 (LST-108)」 절을 본다(화면 없음).

리스트를 팀별로 나누고, 팀원은 자기 팀 리스트만 보고 쓰게 한다. 발송 엔진·캠페인 코드·쿼리, upstream의 권한 판정 코드와 `roles.sql`·`users.sql`·`lists.sql`·`subscribers.sql`의 기존 쿼리는 바꾸지 않았다. 마이그레이션은 **`v6.2.1-axm.8`**(팀)과 **`v6.2.1-axm.9`**(차단 주소 기록)이다. 둘은 따로 배포·되돌릴 수 있다.

### 팀 = 팀 태그 + 리스트 역할
- 팀 태그는 `팀:`으로 시작하는 리스트 태그(`models.TeamTagPrefix`). 팀 하나는 `팀:이름` 태그 하나와, 그 태그를 `roles.axm_team_tag`에 가진 **리스트 역할 하나**(팀 역할)다. 태그의 공백은 `-`가 된다(`마케팅 2팀` → `팀:마케팅-2팀`).
- **팀 역할의 리스트 = 그 태그가 붙은 리스트 전부.** DB 트리거가 맞춘다: `lists`의 태그가 바뀌거나 새 리스트가 생기면(`axm_team_lists_sync`), 역할의 태그가 정해지거나 바뀌면(`axm_team_role_sync`) 자식 행(`parent_id`,`list_id`, 권한 `list:get`+`list:manage`)을 만들고 지운다. 어느 경로(화면·API·뽑기·SQL)로 태그가 붙어도 같다. 권한 판정은 upstream 그대로 이 자식 행을 읽는다.
- 한 리스트에 팀 태그가 둘이면 두 팀 모두에 들어간다. 팀 태그가 없는 리스트는 어느 팀에도 없어 관리자(`lists:*_all`)만 본다. 역할의 팀 태그를 비우면(SQL로만) 들어 있던 리스트는 그대로 남는다.
- 한 사람은 한 팀에만(`users.list_role_id` 하나). 두 팀 리스트에 다 들어 있는 구독자는 양쪽 팀이 다 보고, 구독자 목록·상세에 `other_teams`(팀 이름·리스트 수, 남의 리스트 이름은 없음)로 「다른 팀 리스트에서도 사용 중」을 알린다. `subscribers:get_all`·`lists:*_all`이 없는 사용자에게만 붙는다.

### 팀 API와 규칙
- `GET/POST /api/teams`, `PUT/DELETE /api/teams/:id`, `PUT /api/teams/:id/members`(`roles:get`/`roles:manage`). 팀 만들기 = 팀 역할 만들기. 이름 바꾸기 = 역할 이름·태그와 **그 태그가 붙은 리스트의 태그를 같은 트랜잭션에서** 바꾸기(리스트가 이미 가진 태그로는 못 바꿈). 팀원 넣기는 팀의 「기본 사용자 역할」(`roles.axm_team_user_role_id`, 아래 「쓰기 전사 권한」이 있는 역할·Super Admin 역할은 못 고름)을 함께 주고, 다른 팀·일반 리스트 역할에 있던 사람은 옮긴다. Super Admin은 못 넣고, 쓰기 전사 권한을 가진 사람은 기본 역할이 있어야 넣는다. 팀에 팀원이나 리스트가 있으면 지울 수 없다.
- 팀 역할은 리스트 역할 화면·API로 고치거나 지울 수 없다(400). **리스트 역할을 쓰는 사용자가 있으면 어느 리스트 역할도 지울 수 없다**: `users.list_role_id`가 `ON DELETE CASCADE`라 upstream은 역할을 지우면 그 사용자 계정까지 지운다.
- `GET /api/lists/teams`: 볼 수 있는 리스트의 팀 태그와 리스트 수. 각 팀에 `has_role`(팀 역할이 있는 팀인지, 누구에게나 — 리스트를 만드는 화면이 고를 수 있는 팀을 아는 데 쓴다), `roles:get` 보유자에게만 역할 ID·이름, `lists:get_all`·`lists:manage_all` 보유자에게 「팀 없는 리스트 수」. `GET /api/lists?team=none`은 팀 없는 리스트만. 특정 팀은 기존 `tag=`.
- **리스트는 만들 때 팀이 정해진다**(팀이 하나라도 생긴 뒤부터): 팀원(팀 역할 사용자)은 직접·동적·제외·뽑기 어느 경로로 만들어도 서버가 **자기 팀 태그를 붙이고** 보낸 `팀:` 태그는 버린다. 관리자(`lists:manage_all`)는 존재하는 팀을 하나 이상 골라야 하고(400), 팀 없이 만들려면 `no_team: true`를 명시한다. 팀원 권한: `POST /api/lists`, 뽑기·미리보기, 새 동적 리스트 미리보기는 `lists:manage_all` 대신 「`lists:manage_all` 또는 팀원」(`App.listMaker`). 뽑기는 원본을 볼 수 있어야 하고 뽑은 리스트의 팀은 팀원이면 자기 팀, 관리자면 요청한 팀 또는 원본의 팀(원본에 팀이 없으면 `team` 또는 `no_team` 필수).
- 리스트를 저장할 때 팀원(그리고 `lists:manage_all`이 없는 모든 사용자)은 팀 태그를 못 바꾼다(서버가 기존 팀 태그를 유지). 관리자가 팀 태그를 바꿀 때 모두 떼려면 `no_team: true`. 팀을 바꾸지 않는 저장(팀 없던 리스트 포함)은 그대로 된다.
- API 사용자는 권한을 메모리에 캐시하므로(`cacheUsers`) 팀이 하나라도 있으면 리스트 만들기·고치기·지우기·뽑기, 팀 변경 뒤 캐시를 다시 읽는다.
- `/api/profile`의 `list_role.team_tag`에 팀 태그가 들어간다(화면이 팀원 여부를 안다).

### 팀원이 가질 수 없는 권한 — 쓰기 전사 권한 (LST-68)
- 팀원은 **전사로 읽고 일한다**(이강주 결정 2026-11-25): 반송 화면은 전사 보기 그대로(범위 제한 없음), 동적 리스트의 「전체 구독자」 대상 뽑기, 다른 팀 구독자 열람은 지금 운영과 같다. 막는 것은 **다른 팀의 리스트·캠페인을 고치는 것** 하나다.
- **쓰기 전사 권한** = `lists:manage_all`, `campaigns:manage_all`(`core.TeamWidePerms`, 프론트 `frontend/src/teams.js`의 `TEAM_WIDE_PERMS`와 같은 목록). `lists:manage_all`은 어느 리스트든 고치고 지우고 팀 태그를 바꾸며, LST-42의 「잠긴 구독자」 잠금도 풀어 다른 팀 사람을 고치고 지우고 차단하게 한다. `campaigns:manage_all`은 어느 캠페인이든 고친다. 읽기 권한(`subscribers:get_all`, `bounces:get`, `campaigns:get_analytics`)은 팀 역할에 허용한다. `lists:get_all`·`campaigns:get_all`·`subscribers:get_all`은 팀 역할에 **허용**한다(이강주 결정 B, 2026-11-25): 팀원은 다른 팀 구독자·리스트·캠페인을 읽는다. 대신 **캠페인 쓰기 판정은 `lists:get_all`을 관리 권한으로 읽지 않는다**(아래). SQL에는 목록을 인자(`$2::TEXT[]`)로 넘긴다.
- **캠페인 쓰기는 자기 리스트로 한정 (`lists:get_all`)**: upstream은 `GetPermittedLists(Get|Manage)`로 캠페인 접근을 판정해 `lists:get_all`만 있어도 「전체」였고, `campaigns:manage`가 있으면 다른 팀 캠페인을 고치고 지우고 보내고 다른 팀 리스트로 만들 수 있었다. 이제 `lists:manage_all`·Super Admin이 아니면 쓰기(`checkCampaignPerm`의 관리 쪽, `DeleteCampaigns`, 캠페인 만들기·수정의 리스트 거르기)는 **그 사용자의 리스트 역할에 든 리스트**(`cmd/axm_teams.go`의 `campaignWriteLists`·`campaignWriteListIDs`)로만 허용한다. 읽기(목록·열람·분석)는 그대로 전사다. 시험: `TestListsGetAllDoesNotManageOtherTeamsCampaigns`.
- **혼합 캠페인**: 발송·상태 변경·삭제는 캠페인의 **모든** 받는 리스트에 닿는다. 그래서 쓰기 판정은 「한 곳이라도 내 리스트」(upstream의 `CampaignHasLists`)가 아니라 **「받는 리스트가 전부 내 리스트」**(`core.CampaignListsWithin`, 쿼리 `axm-campaign-lists-within`; 지워진 리스트의 빈 행은 세지 않고, 내 리스트가 하나도 없으면 거절)다. 일괄·조건 삭제의 잠금 쿼리 `axm-lock-campaigns-to-delete`(`queries/axm_audit.sql`)도 같은 기준으로 바꿨다. `lists:manage_all`·Super Admin은 그대로(전부 허용). 이 기준은 `lists:get_all` 이 없는 일반 리스트 역할 사용자에게도 적용된다(전엔 한 곳이면 통과). 읽기는 그대로다.
- **받는 리스트가 모두 지워진 캠페인 (LST-96, AXIOM #155)**: 위 기준은 「내 리스트가 하나 이상」을 요구해서, 받는 리스트가 전부 지워진 캠페인(`campaign_lists` 행은 있고 `list_id` 는 모두 NULL)은 팀원이 저장·예약·테스트 발송·삭제 모두 「권한 거부됨: campaigns:manage」로 막혔다(운영 캠페인 #85: 팀원이 받는 리스트를 직접 휴지통으로 보낸 뒤 손쓸 수 없게 됨). 이제 이 경우만 따로 판정한다(`core.CampaignGoneLists`, 쿼리 `axm-campaign-gone-lists`): 캠페인의 **지워진 리스트마다** 리스트 휴지통(`axm_deleted_lists`)에 그 리스트가 있고, 그 스냅샷의 리스트 역할 행(`roles`, 읽기·관리 권한이 있는 것)에 사용자의 리스트 역할(팀)이 들어 있으며, 캠페인 링크 행(`campaign_links`)이 이 캠페인의 행을 가리킬 때만 그 캠페인을 자기 것으로 본다. 캠페인에 작성자 칸이 없고 `campaign_lists` 에는 이름만 남기 때문에 「원래 팀」의 근거는 휴지통뿐이다. 다른 팀의 리스트가 하나라도 섞였거나, 휴지통에서 비워졌거나(14일 뒤 자동 삭제·영구 삭제), 휴지통 도입 전에 지워진 리스트는 근거가 없어 `lists:manage_all`·`campaigns:manage_all`·Super Admin 만 다룬다(그 거절은 「권한 거부됨」 대신 `campaigns.listsGone.denied` 로 이유를 말한다). 허용되는 범위는 기존과 같은 쓰기 판정이 닿는 곳(저장·삭제·테스트 발송·상태 변경·일괄 삭제 잠금 쿼리 `axm-lock-campaigns-to-delete` 의 `$5`)이고, 새로 고르는 리스트는 `campaignWriteListIDs` 가 내 리스트로만 막으므로 팀 경계는 그대로다. 캠페인 화면은 시작·예약 전에 먼저 저장하는데 지워진 리스트를 id 없는 태그(null)로 보내고 다른 리스트를 고르지 않으면 「잘못된 리스트 ID.」가 되므로, `UpdateCampaign` 은 실제 리스트 ID 없이 저장을 요청받았고 그 캠페인의 리스트가 모두 지워졌으면 같은 `campaigns.listsGone` 으로 400 을 돌려준다(팀원·관리자 모두). 리스트가 없는 캠페인은 예약·시작이 막힌다(`campaigns.listsGone`: 「받는 리스트가 모두 삭제되었습니다. 리스트를 다시 고르세요.」). 휴지통에서 리스트를 복원하면 캠페인 링크도 돌아오므로 이 규칙은 쓰이지 않는다. 시험: `TestCampaignWithAllListsDeletedStaysWithItsTeam`.
- **리스트를 거르지 않고 거절한다 (`lists:get_all`)**: 이 사용자가 캠페인을 만들거나 저장할 때 자기 것이 아닌 리스트를 보내면 403이다(조용히 빼면 의도보다 적은 리스트로 저장·발송된다). `lists:get_all` 이 없는 사용자는 upstream의 걸러내기 그대로다.
- **「내 캠페인」 판정**(`campaignIsOwn`, `cmd/axm_teams.go`): LST-64 대시보드에서 캠페인 읽기 권한과 함께 받는 리스트가 전부 자기 리스트 역할에 있는지 확인한다. `lists:manage_all`·Super Admin은 리스트 범위가 전사다. 전사 읽기 권한을 가진 팀원도 다른 팀·혼합 캠페인은 결과 숫자만 본다.
- **동시 저장**: 팀 기본 역할, 팀원 넣기, 사용자 역할 수정, 관리자 API의 사용자 만들기·수정은 PostgreSQL 트랜잭션 잠금(`pg_advisory_xact_lock(741968)`, `core.beginTeamRoleTx`)을 사용한다. 검증과 저장은 같은 연결에서 실행하며, 커밋·롤백 때 PostgreSQL이 잠금을 해제한다. 프로세스가 여럿이거나 연결 풀이 하나여도 동작한다.
- 네 길(전부 400 + 설명 문구):
  - 팀 만들기·수정의 기본 사용자 역할(`validTeamUserRole`): 쓰기 전사 권한이 있는 역할은 못 고른다(전엔 `lists:*_all`만 걸렀다).
  - 팀원 넣기(`SetTeamMembers`): 쓰기 전사 권한이 있는 사람은 팀에 기본 역할이 있어야 넣고, **팀의 기본 역할 자체가 그 권한을 가졌으면 새 팀원을 넣는 저장을 거절**한다. 이미 있는 팀원만 다시 저장하거나 빼는 것은 된다.
  - 역할 화면의 사용자 역할 수정(`UpdateUserRole` → `guardTeamUserRole`, `cmd/axm_teams.go`): 그 역할이 어느 팀의 기본 역할이거나 팀원이 쓰고 있으면, 저장하려는 권한에 쓰기 전사 권한이 있을 때 거절(`teams.roleInUseByTeam`: 팀 이름·권한 이름). 그 권한이 없는 저장은 통과 — 이미 어긋난 역할은 이 화면에서 권한을 빼서 고친다.
  - 사용자 만들기·수정(`CreateUser`·`UpdateUser` → `guardTeamMemberRole`): **저장될 조합**을 본다(`update-user` 쿼리처럼: 사용자 역할 0 = 지금 역할 유지, 리스트 역할 없음 = 해제, 리스트 역할 0 = 지금 것 유지). 저장 뒤 팀원(리스트 역할이 팀 역할)이면서 사용자 역할이 쓰기 전사 권한을 가졌거나 Super Admin이면 거절(`teams.memberWideRole`). 두 역할 모두 지금 값과 같은 저장(이름·비밀번호만)은 통과.
- **이미 어긋난 구성은 코드가 고치지 않는다.** 배포해도 누구의 접근도 줄지 않는다. `GET /api/teams`가 팀마다 `wide`(기본 역할이 가진 쓰기 전사 권한)와 `wide_members`(그 권한이나 Super Admin 역할을 가진 팀원 수)를 주고, 팀 화면이 경고(「다른 팀 것을 고칠 수 있음」, 역할 이름·권한·인원, 역할 화면 링크)를 띄운다. 팀 수정 창은 어긋난 기본 역할을 「(다른 팀 것을 고칠 수 있는 권한 있음)」 표시로 남기고 저장을 막는다. 사람이 역할 화면에서 권한을 뺀다.
- 세션 사용자는 요청마다 DB에서 읽으므로(`auth.validateSession`) 역할을 고친 뒤 다음 요청부터 적용되고, API 사용자는 `UpdateUserRole`이 캐시를 다시 읽는다. 화면의 `$can`은 프로필을 다시 읽거나 새로고침해야 바뀐다.
- 반송 **읽기**는 건드리지 않았다. 반송 화면·API(`bounces:get`)는 전사 보기다. 반송 **삭제·「모두 차단」**은 LST-73에서 `lists:manage_all`이 없는 사용자에게 잠긴 구독자 규칙을 적용한다(아래 「반송·대시보드·OIDC 가입 경계 (LST-73)」 절).

### 수신거부·차단·삭제는 전사 (`.9`)
- **메일의 수신거부(링크, 페이지 버튼, 원클릭 `List-Unsubscribe-Post`)는 항상 전체 차단이다**: `SubscriptionPrefs`가 `unsubscribe-by-campaign`을 `blocklist=true`로 부른다(SQL은 그대로). 모든 리스트의 구독이 `unsubscribed`가 되고 상태가 `blocklisted`라 어느 팀도 다시 보낼 수 없다. 「구독 설정 관리」(리스트별 선택) 화면은 그대로 리스트별이다.
- `axm_suppressed_emails`(주소의 `sha256(lower(trim(email)))`만 저장, 평문 주소 없음)가 차단된 주소를 기억한다. 트리거: 차단되면 기록(`axm_track_blocklist_ins/_upd`), **차단이 풀릴 때만** 그 주소를 지움(차단된 사람의 이메일을 고쳐도 옛 주소는 차단으로 남고 새 주소도 차단된다 — 풀려면 차단을 풀거나 SQL로), 차단된 사람을 지울 때 남김(`axm_keep_blocklist`, 「차단된 사람 모두 삭제」 포함), 기록에 있는 주소로 새 구독자가 들어오거나 다른 구독자의 이메일이 그 주소로 바뀌면 `blocklisted`(바뀔 때는 모든 구독 `unsubscribed`)(`axm_suppress_new_subscriber`, `axm_suppress_changed_email`; 구독 해지는 문장이 끝난 뒤 지연 트리거 `axm_unsubscribe_blocked_email`이 한다(LST-117 `.29`에서 이 트리거는 없어지고 지연 트리거 `axm_block_cleanup_ins/_upd`가 같은 일을 이전 상태를 남기며 한다) — 구독자 수정 문장이 같은 구독 행을 쓰기 때문), 차단된 사람에게는 어떤 추가 경로로도 새 구독 행이 생기지 않고, 이미 있는 행은 추가 경로가 바꾸지 않는다(`axm_block_subscription`, LST-112 `.28`, 아래 「차단자 행 공통 규칙」). 그래서 지우거나 차단한 사람을 가져오기·API 추가·가입 폼으로 다시 넣어도 되살아나지 않는다. 마이그레이션이 지금 차단된 사람을 기록에 채운다.
- 차단 해제(구독자 수정·PATCH에서 상태를 `blocklisted`에서 바꾸기)는 `subscribers:get_all` 보유자만(403). 기록은 해제하면 지워진다.
- 차단 안 된 사람을 지우는 것은 그냥 삭제다(같은 주소를 다시 가져오면 새로 들어온다). 구독자는 전사에서 한 행이다. **LST-42부터 팀원은 자기가 관리하는 리스트에만 있는 사람만 지우거나 차단한다**(다른 리스트에도 구독 행이 있으면 403, 아래 「팀 경계」 절). 그 전에는 upstream 동작대로 내 리스트 한 곳에만 있어도 통과해 다른 팀 리스트에서도 사라졌다.
- 반송: 설정 `bounce.actions`의 `blocklist`는 차단이라 기록된다. `unsubscribe`(구독만 해지, 상태 enabled)·`delete`(행 삭제)는 같은 주소가 다시 들어오면 되살아나므로 `blocklist`를 권장한다(운영 설정, 코드 변경 아님). SES 억제 목록과는 동기화하지 않는다(listmonk가 차단한 주소는 어차피 안 보내고, SES가 막은 주소는 반송 웹훅이 켜져 있어야 listmonk에 들어온다).

### 차단자 행 공통 규칙 (LST-112, `.28`)
> **LST-117(`.29`)이 이 절의 일부를 바꿨다**: 관리자 차단·편집 화면의 차단·주소를 차단 주소로 바꾸기는 더 이상 모든 구독을 `unsubscribed`(실제 거부)로 바꾸지 않고 **퍼지지도 않는다**(차단이 끝낸 행은 `axm_inactive_by_block` 플래그가 붙은 기계적 비활성). 반송 차단은 「기다리지 않는다」가 아니라 **커밋이 그 사람의 진행 중 추가를 기다린다**. 메일 링크 수신거부는 사람의 거부라 실제 거부로 남고 퍼진다. 아래 절의 해당 문장은 이력이고, 현재 규칙은 「차단 상태 공통 기반 (LST-117, `.29`)」 절이다.

- **규칙**: 차단된(`subscribers.status = 'blocklisted'`) 사람에게는 어떤 추가 경로로도 새 구독 행을 만들지 않고, 이미 있는 행을 활성 상태로 바꾸지도 않는다. 트리거 `axm_block_subscription`(BEFORE UPDATE: 활성으로 바꾸는 갱신은 건너뜀)과 `axm_block_subscription_ins`(BEFORE INSERT: 같은 `(사람, 리스트)` 행이 이미 있으면 통과해 ON CONFLICT의 UPDATE로 넘기고, 없으면 동적 리스트의 `unsubscribed` 행(실제 수신거부가 남기는 제외 행)만 통과, 나머지는 행을 만들지 않음)이 한 함수다. `unsubscribed`로 바꾸는 UPDATE는 트리거의 WHEN에 안 걸려 그대로 통과하므로 편집 화면의 차단·관리자 차단·메일 링크 해지·관리자 리스트 해지·주소를 차단 주소로 바꾸기는 전과 같이 모든 구독을 해지하고 뽑기 원본으로 퍼진다. 전에는 차단자의 행을 `unsubscribed`로 강제해 `axm_propagate_draw_unsub`가 사람이 한 해지로 읽었다(LST-109).
- **이미 차단된 사람의 편집·가져오기·팀 추가는 기존 행을 그대로 둔다**: `upsert-subscriber`(`$8`이어도), `update-subscriber-with-lists`(CTE `prev`가 이 문장 전의 상태를 읽어 「이미 차단된 사람이 차단으로 저장」이면 행을 그대로, 「지금 차단」이면 `unsubscribed`), `axm-update-subscriber-lists`. ON CONFLICT DO UPDATE의 UPDATE 부분도 트리거를 지나므로, BEFORE INSERT가 `RETURN NULL`이었다면 편집 화면의 차단이 기존 행을 해지하지 못했을 것이다(리뷰 지적). 그래서 행이 있으면 INSERT를 통과시킨다.
- **차단자 상태는 `FOR KEY SHARE`로 읽는다**: 구독 행을 쓰는 문장은 사람의 행에 키 공유 잠금을 커밋까지 쥔다. 관리자 차단은 먼저 별도 문장 `SELECT … ORDER BY id FOR UPDATE`(`axm-lock-subscribers`, 한 사람은 `axm-lock-subscriber-uuid`·`-email`)로 잠그고 다음 문장에서 차단한다(`internal/core/axm_draws_block_lock.go`: `blockLocked`). 그러면 쓰고 아직 커밋 안 한 추가를 기다렸다가 새 스냅샷으로 그 행을 본다(#5352). 한 문장 안의 CTE에서 잠가서는 안 된다: 기다리는 동안 커밋된 행을 이 문장의 스냅샷이 못 본다(재현함). 대상: `BlocklistSubscribers`, `BlocklistSubscribersByQuery`(사람을 먼저 고른 뒤 ID로), `BlocklistBouncedSubscribersFiltered`, `UnsubscribeByCampaign`(차단 모드), 가져오기 차단 모드(`upsert-blocklist-subscriber` 앞 `axm-lock-subscriber-email`), 발송 중 차단(`store.BlocklistSubscriber`), 팀원 경로(`BlocklistSubscribersBounded`는 이미 잠그고 있었다). **반송 차단은 기다리지 않는다**: `record-bounce`는 상태를 보통 UPDATE로 바꾸므로(`FOR NO KEY UPDATE`) 키 공유 잠금과 충돌하지 않고, 행은 활성으로 남는 반송의 정상 모양이다.
- **잠금 순서와 교착**: 차단은 ID 오름차순으로 잠근다. 여러 사람을 한 문장으로 넣는 추가도 ID 순으로 넣는다(`add-subscribers-to-lists`와 `…-by-query`의 `ORDER BY`, `execBulkAdd`와 `AddSubscriptions`의 정렬, 휴지통 복원의 `ORDER BY s.subscriber_id`). 그래서 둘이 서로를 기다리는 고리가 생기지 않는다. 가져오기 배치는 파일 순서라 정렬할 수 없지만 가져오기 upsert는 전에도 구독자 행에 `FOR NO KEY UPDATE`를 잡아 같은 모양의 교착 가능성이 이미 있었다(새로 생기지 않음). 차단 쪽은 교착이 나면 트랜잭션을 3번까지 다시 한다. 큰 조건 일괄 추가(한 트랜잭션) 도중의 관리자 차단·링크 해지는 그 추가가 끝날 때까지 기다린다.
- **휴지통 복원**: `RestoreList`가 `axm-trash-restore-mark`로 트랜잭션 설정 `axm.restore_list`에 복원하는 리스트 ID를 넣는다. 그 리스트의 행은 지금 차단된 사람이면 `unsubscribed`로(활성은 강제) 들어오고, `axm_propagate_draw_unsub`는 그 리스트에 대해 아무것도 퍼뜨리지 않는다(복원은 새 해지가 아니다). 설정은 복원 트랜잭션 안에서만 쓴다.
- **`subscribers.updated_at`(#5336·#5337)은 바꾸지 않았다**: 그 값을 동시성 판정에 쓰는 곳이 없다(구독자 표의 열·정렬, 내보내기, `.16`의 채우기뿐. 「읽은 값과 같을 때만 저장」은 캠페인만).
- **바뀐 기대**: 차단된 주소가 다시 들어오면 그 리스트에 `unsubscribed` 행이 생기던 것이 이제 행이 없다(구독자 상세와 리스트의 수신거부 수에 보임). 시험은 `axm_suppress_db_test.go`, 차단자를 먼저 만들고 리스트에 넣던 Cypress 준비는 「리스트에 넣은 뒤 차단」 순서로 바꿨다.
- **시험**: `axm_draws_blocklist_paths_db_test.go` — 경로별 순차(`TestBlockedPathsLeaveRowsAlone`: ID로 추가·가져오기·편집·팀 추가·옵트인 확인·조건 일괄 추가), 진짜 해지가 그대로 퍼짐(`TestRealUnsubscribesStillSpread`: 링크 해지, 관리자의 리스트 해지. 편집 화면·관리자·이메일 변경 차단은 LST-117부터 퍼지지 않아 이 시험에서 뺐다), 복원(`TestRestoreKeepsSourceOfBlocked`), 경로 × {반송, 관리자} × {행 트리거 앞, 뒤} 동시 실행(`TestBlockedWhileAddPathRuns`), 차단 문장 6종 × 커밋 전 추가(`TestAdminBlockSeesRunningAdd`), 반송 대기는 LST-117에서 커밋 대기(`TestBounceCommitWaitsForAdd`)로 바뀜, 정렬한 추가와 차단 30회 교착 시험(`TestAddAndBlockManyDoNotDeadlock`).
- **성능**(로컬 Postgres 17, 합성 데이터, 3회 평균, 한도 +30%): 조건 일괄 추가 10만 명 5.69초 → 5.97초(+5%), ID로 1,000명 추가 56ms → 53ms, 가져오기 5만 행 48.97초 → 52.1초(+6%). 한도 안.
- **되돌리기**: 이전 이미지로 되돌려도 새 트리거는 DB에 남는다. 남은 트리거는 옛 쿼리에서도 차단자의 새 행을 만들지 않는다. 다만 옛 `upsert-subscriber`·`update-subscriber-with-lists`·`axm-update-subscriber-lists`는 이미 차단된 사람의 기존 행에 `unsubscribed`를 직접 쓰므로 그 경로의 전파는 전과 같이 남는다(지금보다 나빠지지 않음). 트리거까지 되돌리려면 `.9`의 `axm_block_subscription`과 `.7`의 `axm_propagate_draw_unsub` 본문을 다시 `CREATE OR REPLACE`하고 `axm_block_subscription_ins`를 지운 뒤 옛 `axm_block_subscription` 트리거(`BEFORE INSERT OR UPDATE … WHEN (NEW.status != 'unsubscribed')`)를 다시 만든다. 실행은 사람이 한다.
- **마이그레이션 `v6.2.1-axm.28`**: 함수 2개 재정의, 트리거 1개 교체와 1개 추가. 표·시퀀스 없음. schema.sql과 본문이 같다(`TestDynamicDBMigrationParity`). 번호는 LST-108의 `.27`과 무관하게 `.28`을 쓴다(`pendingMigrations`는 기록되지 않은 낮은 번호도 돌린다).

### 화면 (LST-24)
- 사용자 메뉴 아래 **「팀」**(`/admin/users/teams`, `frontend/src/views/Teams.vue`·`components/TeamForm.vue`·`TeamMembers.vue`): 팀 만들기·이름 바꾸기(리스트 태그 같이 바뀜 경고)·팀원 넣고 빼기(다른 팀에서 옮겨 옴, 역할 바뀜 경고)·팀원 기본 사용자 역할·삭제(팀원·리스트 없을 때만). 리스트 역할 화면에서 팀 역할은 읽기 전용(「팀 (자동 관리)」, 팀 화면 링크).
- 리스트 목록: 팀 배지(`팀:` 접두사는 뗌), 관리자용 「팀」 필터(`?team=` 주소에 남음, 「팀 없음」은 `team=none`)와 「팀 없는 리스트 N개」 링크, 팀원 화면에는 내 팀 표시와 「새로 만들기」·뽑기 버튼(`$canCreateList()`). 리스트 만들기·편집 창의 「팀」 칸(관리자: 선택, 새 리스트는 필수, 「팀 없음(관리자 전용)」은 `no_team`; 팀원: 고정), 뽑기 창의 「새 리스트의 팀」, 동적 리스트 「제외 리스트 새로 만들기」의 팀. 태그 입력 칸에서는 팀 태그를 빼고 보여 주며 저장 때 합친다(`frontend/src/teams.js`).
- 구독자 목록·상세: `other_teams`로 「다른 팀 리스트에서도 사용 중 · 팀 이름 N개」 표시. 삭제·차단 확인의 경고 한 줄은 LST-42에서 잠금 표시와 「N명 제외」 안내로 바뀌었다(아래 「팀 경계」 절). 차단된 구독자의 상태 칸은 `subscribers:get_all`이 없으면 잠긴다.
- 공개 수신거부 화면(`static/public/templates/subscription.html`): 「향후 모든 이메일 구독 해지」 체크박스를 없애고 「모든 메일 구독 해지」 버튼과 설명, 완료 문구에 「어느 리스트의 메일도 받지 않음」을 적었다(새 문구 `public.unsubAll*`는 영어·한국어만, 다른 언어는 영어). 「환경설정 관리」 화면은 그대로.
- 프로필을 다시 읽는다(`$refreshProfile()`): 팀원이 리스트를 만들거나 뽑은 뒤 `$canList`가 새 리스트를 알게 한다.

### 측정 (로컬 Postgres 17, 합성 데이터)
| 항목 | 시간 |
|---|---|
| 팀 역할 5개·리스트 500개에서 리스트 태그 저장 1건(트리거 포함) | 약 2ms |
| 역할 태그 저장 1건(리스트 100개 맞춤) | 약 5ms |
| 구독자 10만 명 추가, 차단 기록 1만 행 / 트리거 없이 | 약 1.2초 / 약 1.0초 |
| 구독 행 10만 개 추가 / `axm_block_subscription` 없이 | 약 6.9초 / 약 5.0초 |
| 구독 행 10만 개 수신거부(트리거는 `WHEN`으로 건너뜀) | 약 1.8초 |
구독자 수와 무관한 작업은 리스트·역할 행만 만진다.

### 운영 반영 때
2026-11-17 17:11 KST(08:11 UTC), LST-28에서 기존 수신거부자를 **B안**으로 한 번 정리했다. 구독 행이 하나 이상이고 모두 `unsubscribed`인 `enabled` 구독자 **1명만 차단**했으며 `disabled`는 제외했다. 백업 1회 성공 뒤 B 조건과 보관한 ID로 차단 API를 1회 실행했다. B 대상은 1→0명, enabled는 397,584→397,583명, 차단은 387→388명이며 일부 수신거부 13명·구독 없는 enabled 1명과 대상의 구독 행은 그대로다. 이후에도 「구독 설정 관리」에서 전부 끄거나 관리자가 리스트에서 구독을 해지한 사람은 `enabled`로 남는다. 이번 처리는 일회 정리이며 이 경로들의 동작이나 반송 설정을 바꾸지 않았다.

- 이미지 교체 = `--upgrade` = `.8`·`.9`. `.9`가 테이블 하나(`axm_suppressed_emails`)를 만든다. 기본 권한으로 백업 역할이 읽지만 교체 뒤 「못 읽는 테이블·시퀀스 0개」를 확인하고 백업을 1회 돌린다.
- 순서: 이미지 교체 → 팀 화면에서 팀 만들기(팀 이름은 `팀:` 뒤 글자가 태그와 정확히 같아야 한다) → 리스트에 팀 태그 붙이기(리스트 편집 창) → 팀원용 사용자 역할(`*_all` 없는 것)을 만들어 팀의 기본 사용자 역할로 지정 → 팀원 넣기. 되돌리기: 사용자 역할을 `operator`로 돌리면 즉시 전부 보인다.
- 이전 이미지로 되돌려도 컬럼·트리거는 남아 동작한다(차단 기록 트리거가 남아 차단이 유지되는 쪽으로 안전).
- 새 사용자(OIDC)의 기본 사용자 역할 `viewer`에는 `subscribers:get_all`·`campaigns:get_all`이 있어 팀 배정 전에는 전체를 본다(운영 설정).
- upstream을 따라갈 때: `lists.go`의 `CreateList`/`UpdateList`/`GetLists`, `roles.go`의 `UpdateListRole`/`DeleteRole`, `users.go`의 프로필, `subscribers.go`의 목록·단건·수정·PATCH, `public.go`의 `SubscriptionPrefs`, `handlers.go`의 라우트 3줄과 팀 라우트에 포크 줄이 있다. `schema.sql`의 `.8`·`.9` 블록은 마이그레이션과 글자 단위로 같다(시험이 확인).

## 팀 경계: 구독자 쓰기 권한과 목록 중복 (LST-42)

구독자는 전사에 한 행이다. upstream은 「구독자가 내가 읽는 리스트 한 곳에라도 있으면」 그 행을 고치고 차단하고 지우게 한다(`hasSubPerm`, `has-subscriber-list`). 그래서 한 팀의 팀원이 다른 팀 리스트에도 있는 사람을 바꿀 수 있었다. 이 절은 그 판정을 읽기와 쓰기로 나눈다. 마이그레이션은 없다. upstream의 `queries/subscribers.sql`과 `hasSubPerm`은 바꾸지 않았다.

### 규칙
- **대상**: `lists:manage_all`이 없는 사용자(Super Admin 제외). 팀원, 일반 리스트 역할, `lists:get_all`만 있는 역할, API 토큰 사용자가 모두 같다.
- **잠긴 구독자**: 구독 행(`subscriber_lists`, 상태 무관 — 수신거부 행과 동적 리스트의 제외 행 포함)이 **내가 `list:manage`를 가진 리스트 밖에 하나라도 있는** 구독자. 팀 태그가 둘인 리스트는 두 팀 모두 manage라서 그 리스트에만 있는 사람은 두 팀 모두에게 잠기지 않는다. 팀 없는 리스트에 함께 있는 사람은 잠긴다. 구독 행이 하나도 없는 사람(어느 팀의 것도 아님)은 잠기지 않는다. 팀원은 읽기 판정(내 리스트에 있어야 함)에서 걸려 손댈 수 없고, `lists:get_all`이 있는 역할은 종전처럼 읽고 바꿀 수 있다.
- **읽기는 그대로**: 목록, 상세, 활동, 개인정보 내보내기, CSV 내보내기, 옵트인 메일 재발송(`hasSubPerm`).
- **구독자 행을 바꾸는 일은 잠긴 사람에게 403**(`deleteSubs`·`blocklistSubs`·`deleteSubBounces`, 문구 `teams.sharedLocked`에 잠긴 ID): 차단(`PUT /api/subscribers/:id/blocklist`, `PUT /api/subscribers/blocklist`), 삭제(`DELETE /api/subscribers/:id`, `DELETE /api/subscribers`), 반송 기록 삭제(`DELETE /api/subscribers/:id/bounces`). ID 여러 개 중 하나라도 잠겼으면 **요청 전체가 거부**되고 아무도 바뀌지 않는다.
- **수정(`PUT`·`PATCH /api/subscribers/:id`)**: 잠긴 사람은 이름·이메일·상태·속성 중 하나라도 지금 값과 다르면 403. 모두 같으면 통과하고(수정 창에서 리스트만 바꾼 저장), **구독자 행은 아예 쓰지 않고** 내 리스트의 구독 행만 바꾼다(`updateSub` → `core.UpdateSubscriberBounded`, 쿼리 `axm-update-subscriber-lists`). 속성을 다시 직렬화해 쓰지 않으므로 JSON 숫자로 정확히 못 담는 큰 정수(2^53 초과)도 그대로 남고 `updated_at`도 안 바뀐다. 비교는 저장 쿼리가 읽는 방식대로다: 빈 이메일·이름·상태는 「변경 없음」, 이메일은 대소문자 무시, 이름은 앞뒤 공백 무시, 속성은 JSON 값 비교(`PUT`에서 `attribs`를 빼면 `{}`로 덮는 요청이라 「변경」).
- **내 리스트의 구독 바꾸기는 잠긴 사람에게도 된다**: `PUT /api/subscribers/lists(/:id)`, `PUT /api/subscribers/query/lists`, 수정 저장의 `lists`. 내 manage 리스트의 행만 바뀐다. **manage 리스트가 하나도 없는 사용자의 수정 저장은 어떤 구독도 지우지 않는다**(`ownListsOnly`): upstream은 빈 배열을 「모든 리스트」로 읽어, 읽기 전용 역할이 수정 창을 그대로 저장하면 그 사람의 모든 구독을 지웠다.
- **조건 일괄 삭제·차단**(`POST /api/subscribers/query/delete`, `PUT /api/subscribers/query/blocklist`, 화면의 「전체 선택」): 잠긴 사람을 건너뛴다(오류 없음). upstream의 한 문장(`delete-subscribers-by-query` 등)은 문장이 시작될 때의 소속으로 대상을 골라, 실행 중에 다른 팀이 넣은 구독까지 지우거나 차단할 수 있다. 그래서 이 사용자에게는 쓰지 않는다(`bulkByQuery` → `core.BulkByQueryBounded`): ① 사용자의 조건에 `core.SharedSubscriberExclusion(manage 리스트)`를 `AND`로 붙여 대상 ID를 고르고(내보내기 쿼리 `query-subscribers-for-export` — 조건·리스트·구독 상태를 같은 방식으로 읽고, 허용된 테이블만 쓰는지도 확인한다), ② **한 트랜잭션에서** 그 사람들의 구독자 행을 `FOR UPDATE`로 잠근 뒤 잠김 여부를 **다시 읽어** 잠기지 않은 사람만 삭제·차단한다. 도중에 오류가 나면 전부 되돌아가 아무도 바뀌지 않고(응답 500, 감사 기록 없음), 대상이 많으면 그만큼 행 잠금을 오래 쥔다. 붙이는 조건은 정수 ID만 들어간 `NOT EXISTS`이고 `subscribers:sql_query` 검사 대상이 아니다. 감사 기록의 건수는 **실제로 처리한 수**(`detail.counted="done"`: 잠근 시점에 아직 있던, 잠기지 않은 사람 — 그 사이 다른 요청이 지운 사람은 세지 않는다), `detail.skipped_shared`는 건너뛴 수(직전에 정확히 센 「조건에 맞는 수 − 잠기지 않은 수」에 두 번째 판정에서 빠진 수를 더한 값), `detail.query`에는 사용자의 조건만 남는다. 관리자(`lists:manage_all`)는 upstream 문장 그대로다.
- **가져오기**: 이 사용자의 `overwrite_userinfo`는 서버가 끈다(옛 `overwrite`는 `overwrite_subscription_status`만 남긴다). 이미 있는 주소의 이름·속성은 바뀌지 않고, 새 사람은 파일대로 들어가며, 내 리스트의 구독 상태 덮어쓰기는 그대로 된다. 감사 기록 `import.start`에 실제 적용된 값이 남는다. 차단 모드 가져오기는 그대로다(전사 차단).
- **판정과 변경은 한 트랜잭션**이다(`internal/core/axm_sub_boundary.go`의 `boundedTx`): 대상 구독자 행을 `FOR UPDATE`로 잠그고(`axm-lock-subscribers`) 잠김 여부를 읽은 뒤 삭제·차단·반송 삭제·수정을 실행한다. 새 구독 행은 외래 키 때문에 구독자 행의 key-share 잠금이 필요하므로, 다른 팀이 같은 순간에 넣는 구독은 판정에 보이거나 변경이 끝날 때까지 기다린다. ID로 하는 쓰기와 조건 일괄(위) 모두 이 방식이다.
- 차단 해제는 종전대로 `subscribers:get_all` 보유자만.

### API 응답
- `GET /api/subscribers`, `GET /api/subscribers/:id`: 대상 사용자에게 잠긴 구독자마다 `edit_locked: true`가 붙는다(아니면 필드 없음). `other_teams`(활성 구독·읽을 수 없는 리스트 기준)와 기준이 달라, 다른 팀 리스트에 수신거부 행만 남은 사람은 `other_teams` 없이 `edit_locked`만 붙는다.

### 목록 중복 행
- upstream `query-subscribers`·`query-subscribers-count`는 리스트 ID가 2개 이상이면 `subscriber_lists`를 조인해, 그중 두 곳에 있는 사람을 두 줄로 돌려주고 수도 행 수로 센다. 팀원이 리스트를 고르지 않고 목록을 열면 자기 리스트 전부가 들어가 이 경우가 된다.
- 리스트 ID가 **2개 이상일 때만** `axm-query-subscribers-multi`·`axm-query-subscribers-multi-count`(`queries/axm_teams.sql`)를 쓴다. 같은 조인·조건으로 ID만 고르고 구독자는 한 번씩 읽으며, 수는 `COUNT(DISTINCT subscribers.id)`다. 조인이 안쪽에 남아 있어 `subscriber_lists.status = ...` 같은 SQL 조건과 구독 상태 필터가 그대로 동작한다. 관리자(리스트 ID 없음)와 리스트 하나를 고른 경우는 upstream 쿼리 그대로다.

### 화면
- 구독자 목록: 잠긴 행은 삭제 아이콘 자리에 자물쇠(`data-cy=btn-delete-locked`, 툴팁 `teams.lockedRow`). `other_teams` 배지가 없는 잠긴 행에는 「다른 팀 리스트에 기록 있음」(`data-cy=locked-record`). 선택 일괄 차단·삭제는 잠긴 사람을 빼고 보내며 확인 창이 「선택한 N명 중 K명 제외」를 알린다. 전원이 잠겼으면 실행 버튼 없는 안내만 뜬다. 「전체 선택」은 「이 중 다른 팀 리스트에도 있는 사람은 제외됩니다」를 알린다. `subscribers:get_all`이 없고 리스트가 2개 이상인 사용자가 리스트를 고르지 않고 「전체 선택」으로 차단·삭제·리스트 변경·내보내기를 누르면 확인 창 전에 「리스트를 먼저 고르세요」로 막는다(`Subscribers.vue`의 `needListForAll`, 서버 요청 없음). 차단·삭제가 끝나면 서버가 돌려준 처리 건수로 「N명을 처리했습니다. 다른 팀 리스트에도 있는 K명은 제외됐습니다」 또는 「처리된 사람이 없습니다(0명)」를 알린다. 응답은 `lists:manage_all`이 없는 사용자에게만 `data: {done, skipped}`이고(`bulkByQueryResp`), 전체 관리자 응답은 upstream 그대로 `data: true`다(LST-69).
- 구독자 수정 창: 잠긴 사람은 맨 위 안내(`data-cy=locked-notice`)와 함께 이메일·이름·상태·추가 정보가 잠긴다. 리스트 선택과 저장은 그대로이고, 저장은 `PATCH`로 리스트(`lists`, 사전 확인을 켰으면 `preconfirm_subscriptions`)만 보낸다. 상세 링크(`/subscribers/:id`)로 열 때 응답의 속성 키를 camelCase로 바꾸던 것을 그만뒀다(`getSubscriber`; 전에는 `customer_id`가 `customerId`로 보이고 저장하면 그렇게 바뀌었다). 반송 기록 「삭제」 링크는 숨긴다.
- 가져오기: 대상 사용자에게 「사용자 정보 덮어쓰기」 스위치는 꺼진 채 잠기고 이유를 적는다.
- 활동 기록: `skipped_shared`가 「다른 팀 리스트에도 있어 제외한 수」로 나온다.
- 관리자(`lists:manage_all`) 화면은 그대로다.

### 측정 (로컬 Postgres 17, 합성 데이터)
구독자 400,000명, 구독 행 546,227개, 리스트 14개(팀 가 6개·팀 나 6개·팀 없음 2개), 2개 이상 리스트에 있는 사람 130,730명(32.7%), 한 리스트는 156,428명. 팀 가의 리스트에는 270,986명(구독 행 306,436개)이 있고 그중 76,877명이 잠긴 구독자다. 앱이 보내는 SQL을 psql에서 7회 돌린 중앙값이다(`~/.herdr-projects/reports/listmonk/42/harness/perf.py`).

| 항목 | 시간 |
|---|---|
| 팀원 목록 첫 페이지(20명), upstream 쿼리(중복 있음) / multi 쿼리 | 0.5ms / 0.8ms |
| 팀원 목록 500쪽(offset 10,000), upstream / multi | 3.4ms / 6.1ms |
| 팀원 목록 수 세기, upstream(행 306,436) / multi(사람 270,986) | 56.5ms / 80.2ms |
| 팀원 이름 검색(「Person 1234」, 111명) multi 목록 / 수 | 424.7ms / 193.9ms |
| 관리자 목록 첫 페이지(리스트 없음, 쿼리 변경 없음) | 0.4ms |
| 리스트 하나(15만 명) 첫 페이지(쿼리 변경 없음) | 0.7ms |
| 잠김 판정 50명(`axm-subscriber-locked`) | 0.5ms |
| 15만 명 리스트 조건 일괄 수 세기, 제외 조건 없음 / 있음(120,758명 남음) | 42.7ms / 89.9ms |

이름 검색은 upstream과 같은 정규식 전체 훑기라 느리다(이번 변경과 무관). 운영 수치(Q1~Q3)는 코디네이터가 Railway Query 복구 뒤 실행한다.

### 남긴 것
- ~~반송 화면의 「모두 차단」은 팀과 무관하게 전원을 차단한다~~ → LST-73에서 `lists:manage_all`이 없는 사용자는 잠긴 사람을 건너뛴다(아래 「반송·대시보드·OIDC 가입 경계 (LST-73)」 절). 선택 차단은 구독자 ID로 보내므로 잠긴 사람이 섞이면 403이다.
- 팀원이 리스트를 고르지 않고 「전체 선택」 일괄 작업이나 CSV 내보내기를 하면 아무것도 처리되지 않는다(upstream의 `query-subscribers-template`·`query-subscribers-for-export`가 `list_id = ALL(리스트들)`이라 리스트가 2개 이상이면 거짓). 쿼리는 upstream 그대로 두고, 화면이 리스트를 고르게 한다(위 「구독자 목록」, LST-69). 리스트가 1개뿐인 사용자는 막지 않는다.
- 옵트인 메일 재발송은 읽기 규칙을 따른다(구독자를 바꾸지 않는다).

### 반송·대시보드·OIDC 가입 경계 (LST-73)

LST-64·LST-68에서 따로 적어 둔 세 구멍을 막았다. 마이그레이션은 없다. 읽기 범위는 그대로다(팀원은 전사로 읽는다).

- **반송 삭제·「모두 차단」** (`cmd/axm_bounce_boundary.go`, `internal/core/axm_bounce_boundary.go`, 쿼리 `axm-bounce-subscribers`·`axm-delete-bounces-of`·`axm-bounced-subscribers`): 대상은 `lists:manage_all`·Super Admin이 아닌 사용자다. 반송 기록은 구독자의 것이고, 지우면 hard 반송으로 막아 둔 주소가 풀리며(LST-56), 「모두 차단」은 사람을 차단한다. 그래서 **잠긴 구독자**(구독 행이 내가 `list:manage`를 가진 리스트 밖에 하나라도 있는 사람. 위 「규칙」과 같은 판정, `axm-subscriber-locked`)의 반송은 건드리지 못한다. 구독 행이 하나도 없는 사람은 잠기지 않는다.
  - 반송 삭제 `DELETE /api/bounces/:id`, `DELETE /api/bounces?id=…`: **하나라도 잠긴 사람의 것이면 요청 전체가 403**(`teams.bounceLocked`, 구독자 ID)이고 아무것도 지워지지 않는다.
  - 「전체 선택」 삭제 `DELETE /api/bounces?all=true(&campaign_id&source)`와 「모두 차단」 `PUT /api/bounces/blocklist`: 잠긴 사람을 **건너뛴다**(오류 없음). 후보(반송이 있는 사람)를 먼저 읽고, `boundedTxPresent` 한 트랜잭션에서 잠그고 → 잠김 다시 읽기 → **아직 반송 기록이 남은 사람만 다시 확인**(후보를 읽은 뒤 마지막 반송이 정리된 사람은 차단하지 않는다, `axm-bounced-among`. 반송 삭제는 구독자 행을 잠그지 않으므로 이 확인이 그 반송 행을 `FOR UPDATE` 로 트랜잭션 끝까지 잡는다: 그 사이 관리자의 삭제는 차단이 끝날 때까지 기다린다) → 변경한다. 그 사이 다른 팀이 넣은 구독도 막는다. 전체 삭제는 후보 읽기 뒤에도 삭제 문장이 필터를 다시 읽는다.
  - (LST-107) 「모두 차단」도 삭제와 같은 필터를 받는다: `PUT /api/bounces/blocklist(?campaign_id&source)`. 걸러 본 반송 화면의 「전체 선택 → 차단」은 그 필터 안에 반송이 있는 사람만 차단하고(쿼리 `blocklist-bounced-subscribers`·`axm-bounced-subscribers`, 잠금 뒤 재확인 `axm-bounced-among` 모두 같은 조건), 읽는 규칙·거부 문구는 삭제와 같다(`parseBounceFilter`: 빈 값·숫자 아님·두 개·잘못 인코딩된 쿼리는 400, 필터로 읽지 않고 전원으로 바꾸지 않는다). 쿼리가 없으면 예전처럼 반송이 있는 사람 전원. 감사 `detail`에 필터가 있으면 `campaign_id`·`source`가 붙는다.
  - 응답: 이 사용자에게는 `data: {done, skipped}`(`done` = 지운 반송 기록 수 또는 차단한 사람 수, `skipped` = 건너뛴 반송 기록 수 또는 사람 수. 삭제의 `skipped`는 잠금을 쥔 뒤 **다시 읽은**(반송 행도 `FOR UPDATE`로 잠가 아직 커밋 안 된 관리자 삭제를 기다린다) 값이라, 관리자가 그 사이 먼저 지운 기록은 세지 않고 ID 삭제를 거절하는 근거도 되지 않는다), `lists:manage_all`이면 upstream처럼 `data: true`. 화면(`Bounces.vue`)은 `skipped`가 있으면 「일부 반송 기록이 제외됐습니다」 안내를 띄운다. 「모두 차단」 감사 기록(`subscriber.blocklist`, `via: bounces`)의 건수는 실제 차단한 수이고 `detail.skipped_shared`·`counted: "done"`이 붙는다. 관리자는 예전 문장 그대로다.
  - 이 사용자의 선택 차단(`PUT /api/subscribers/blocklist`)과 구독자 화면의 반송 기록 삭제는 LST-42에서 이미 같은 규칙이다.
- **대시보드 숫자** (`cmd/axm_dashboard.go` `dashboardPerms`): `/api/dashboard/charts`(일별 열람·클릭 추이)는 `campaigns:get_analytics`가 있어야 하고(분석 라우트와 같다), `/api/dashboard/counts`는 전사 건수라서 `lists:get_all`, `lists:manage_all`, `subscribers:get_all`, `campaigns:get_all`, `campaigns:manage_all`, `campaigns:get_analytics` 중 하나가 있어야 한다(Super Admin 역할은 늘 통과). 내 리스트만 읽는 역할(`list:get`·`campaigns:get`·`subscribers:get`)은 403이다. 프론트(`Dashboard.vue`의 `DASHBOARD_PERMS`, 같은 목록)는 그 역할에게 건수 요청도 카드도 내지 않고 「통계를 보려면…」 안내만 둔다. 이전에는 로그인한 누구에게나 전사 건수가 나왔다(upstream 설계). **운영에서 팀원 역할에 위 여섯 중 하나도 없으면 홈의 건수 카드가 사라진다**(캠페인 분석 권한이 있으면 그대로).
- **OIDC 자동 가입** (`cmd/auth.go` `createOIDCUser`): 첫 로그인에 사용자를 만들 때 `CreateUserWithTeamRole`(관리자 사용자 API와 같은 `guardTeamMemberRole`)을 쓴다. 설정의 기본 사용자 역할이 쓰기 전사 권한(`lists:manage_all`, `campaigns:manage_all`)이나 Super Admin이고 기본 리스트 역할이 팀 역할이면 사용자를 만들지 않고 로그인 화면에 `teams.memberWideRole` 오류를 띄운다(로그인도 안 된다). 팀이 없는 리스트 역할이면 전과 같다. 이미 있는 사용자의 OIDC 로그인은 역할을 바꾸지 않는다.

### upstream을 따라갈 때
- (LST-73) `cmd/bounce.go`의 `DeleteBounces`·`DeleteBounce`·`BlocklistBouncedSubscribers`(`a.deleteBounces`와 「모두 차단」 앞의 `GetPermittedLists` 분기), `cmd/handlers.go`의 대시보드 라우트 2줄(`pm(…, dashboardPerms...)`), `cmd/auth.go`의 `createOIDCUser`(`CreateUserWithTeamRole`).
- (LST-68) `cmd/campaigns.go`: 캠페인 만들기·수정의 `campaignWriteListIDs` 두 곳, `DeleteCampaigns`의 `campaignWriteLists` 한 줄, `checkCampaignPerm`의 관리 쪽 분기(`CampaignListsWithin`)(upstream의 `GetPermittedLists(Get|Manage)` 줄은 그대로 두고 그 아래에서 덮어쓴다). upstream이 캠페인 접근 판정을 바꾸면 이 네 곳을 다시 본다. `cmd/roles.go` `UpdateUserRole`의 `guardTeamUserRole`, `cmd/users.go` `CreateUser`·`UpdateUser`의 `guardTeamMemberRole`(본문은 `cmd/axm_teams.go`). 새 권한이 생기면 쓰기 전사 권한 목록(`core.TeamWidePerms`, `teams.js`)을 다시 본다.
- `cmd/subscribers.go`: `GetSubscriber`·`QuerySubscribers`의 `attachLocked`, `UpdateSubscriber`·`PatchSubscriber`의 `updateSub`, 차단·삭제·반송 삭제 5곳의 `blocklistSubs`·`deleteSubs`·`deleteSubBounces`(upstream의 `hasSubPerm` 줄은 그대로), 조건 일괄 2곳의 `guardBulkQuery`·`bulkByQuery`. upstream이 `update-subscriber-with-lists`의 구독 부분을 바꾸면 `axm-update-subscriber-lists`에도 넣는다. `cmd/import.go`의 `restrictImportOverwrite` 한 줄. `internal/core/subscribers.go`의 `QuerySubscribers`·`getSubscriberCount`에 「리스트 2개 이상이면 multi 문장」 두 블록(upstream의 `stmt` 줄은 그대로 두고 그 아래에 덧붙였다 — CodeQL이 그 줄의 변경을 새 경고로 본다).
- upstream이 `query-subscribers`의 조인·조건을 바꾸면 `axm-query-subscribers-multi`(-count)에도 같은 변경을 넣는다.
- 판정 코드는 `cmd/axm_sub_boundary.go`·`internal/core/axm_sub_boundary.go`, 시험은 `cmd/axm_sub_boundary_db_test.go`·`internal/core/axm_sub_boundary_test.go`·`frontend/cypress/e2e/list-teams.cy.js`.

## 감사 기록과 리스트 휴지통 (LST-27)

누가 무엇을 했는지 남기고, 리스트 삭제를 되돌릴 수 있게 한다. 리스트를 전사 공유로 두고 팀원에게도 넓은 권한(operator, `*_all`)을 주는 운영을 받치는 장치다. 마이그레이션은 **`v6.2.1-axm.10`**(감사 기록)과 **`v6.2.1-axm.11`**(휴지통)이고 둘 다 테이블·인덱스만 추가한다. 기존 쿼리 이름·인자, 발송 엔진, upstream의 `delete-lists` 쿼리와 트리거는 바꾸지 않았다. `schema.sql`의 두 블록은 마이그레이션과 글자 단위로 같다(`TestDynamicDBMigrationParity`가 확인).

### 감사 기록 (`axm_audit_log`, `.10`)

한 줄에 누가(사용자 ID·사용자명·이름·종류)·언제·무엇을(`action`)·대상(종류·ID·이름)·건수·`detail`(JSONB)이 들어간다. 사용자 ID에는 외래 키가 없고 이름을 복사해 두어 계정이 지워져도 남는다. API 토큰 계정은 `user_type=api`, 서버가 스스로 한 일(휴지통 만료)은 `system`이다. 핸들러가 **동작이 성공한 뒤** 기록한다(실패한 요청·403은 기록이 없다). 기록 쓰기가 실패하면 서버 로그에만 남기고 이미 일어난 동작의 응답은 바꾸지 않는다(동작은 성공했는데 실패로 답하지 않기 위해). 기록은 화면·API에서 고치거나 지울 수 없다(조회 API만 있다). 감사 화면의 도움말(`audit.help`)은 남기는 행동을, 둘째 줄(`audit.notLogged`)은 남기지 않는 것(구독자 추가·수정, 차단 해제, 캠페인 만들기·내용 수정(보내는 주소 포함), 반송 삭제, 템플릿·미디어)을 적는다. 설정 변경(`settings.update`)은 바뀐 항목 이름(`axm.from_addresses` 등)만 남기고 값은 남기지 않는다(LST-69). 행동 목록의 기준은 `frontend/src/audit.js`의 `AUDIT_ACTIONS`다. 기록하는 행동을 더하거나 빼면 두 문구도 고친다.

| 영역 | action |
|---|---|
| 리스트 | `list.create`(뽑기로 만든 리스트 포함, `drawn_from`), `list.update`(바뀐 항목: 이름은 전→후), `list.team_change`(팀 전→후), `list.delete`(구독 행 수), `list.restore`, `list.purge`(system) |
| 열 묶음 | `preset.create`, `preset.update`(바뀐 이름·열은 전→후), `preset.delete`(건수 = 크리에이터로 돌아간 리스트 수) — 화면의 영역은 리스트 |
| 구독자 | `subscriber.delete`, `.blocklist`(편집 창에서 상태를 차단으로 바꾼 경우·반송 화면 일괄 차단 포함), `.lists_add`, `.lists_remove`, `.lists_unsubscribe`, `.gc`(유지보수의 구독자·미확인 구독 정리) |
| 가져오기 | `import.start`, `import.stop`, `import.finish`(처리 건수, 행위자는 시작한 사람) |
| 캠페인 | `campaign.start`(재개 포함), `.schedule`, `.unschedule`, `.pause`, `.cancel`, `.delete` |
| 권한 | `role.create/update/delete`(바뀐 권한), `team.create/update/delete/members`, `user.create/update/delete`(바뀐 항목), `user.twofa` |
| 설정 | `settings.update` — **바뀐 key 이름만**. 값은 기록하지 않는다(SMTP 비밀번호 등) |

**개인정보**: 구독자 이메일·이름·추가 정보 값은 기록하지 않는다. 구독자는 ID(한 명) 또는 건수(여러 명)만 남는다. query 방식 일괄 처리의 검색어·SQL 조건·추가 정보 조건은 무엇을 처리했는지 알 유일한 단서라 남기되, `@` 둘레의 문자열(`kim.lee@`처럼 주소의 일부도 포함)과 `%40`로 쓴 주소는 `[email]`로 바꾸고 500자로 자른다(`scrubAuditText`). 이름·전화번호처럼 이메일이 아닌 개인정보가 검색어·조건에 들어 있으면 입력한 그대로 남는다(알아볼 방법이 없다). 그런 값을 조건에 쓰지 않도록 운영 안내에 적는다. 가져오기 파일 이름·요청 IP·User-Agent·사용자 이메일·비밀번호는 기록하지 않는다(사용자 변경은 「이메일 변경됨」「비밀번호 변경됨」만. 사용자 역할·리스트 역할이 바뀌면 이전 역할 이름 → 새 역할 이름이 남는다).

**건수**: ID 방식은 ID 개수다. query 방식은 **실행 직전에 같은 조건으로 센 수**라서(`detail.counted="before"`) 그 사이에 다른 변경이 있으면 실제와 한두 건 다를 수 있다. 검색어·SQL 조건·리스트·구독 상태 중 하나라도 있으면 그 조건으로 정확히 센다. 조건이 전혀 없는 「전체」만 캐시된 구독자 수를 쓴다(캐시는 검색어를 무시하므로 조건이 있을 때는 쓰지 않는다 — `TestAuditBulkCountsAreReached`). upstream core 함수의 시그니처는 바꾸지 않았다. 반송 화면의 일괄 차단은 반송 기록이 있는 구독자 수를 직전에 센다.

**보기**: 설정 › 활동 기록(`/settings/audit`, 권한은 로그와 같은 `settings:get`). 기간·사람·영역·동작·대상 이름으로 거르고 행을 펼치면 자세히가 나온다. API는 `GET /api/audit`(`from`, `to`, `user_id`, `area`, `action`, `query`, `page`, `per_page`)와 `GET /api/audit/users`. 전용 권한(`audit:get`)이 필요해지면 `permissions.json`과 역할 화면에 추가한다.

**보관**: 12개월(`core.AuditRetentionMonths`, 발송 기록 `SendRetentionMonths`와 같음). 하루 한 번(18:35 UTC)과 부팅 1분 10초 뒤에 지운다. 개인정보 안전성 확보조치 기준의 접속기록 보관(1년, 일정 규모 이상은 2년)이 이 시스템에 해당하는지는 확인하지 못했다. 해당하면 상수만 24로 바꾼다.

### 리스트 휴지통 (`axm_deleted_lists`, `axm_deleted_list_subs`, `.11`)

`DELETE /api/lists/:id`·`DELETE /api/lists`(여러 건·검색·전체 선택)는 **한 트랜잭션에서** 리스트 행(JSONB)·삭제자·삭제 시각·구독 행 수와 그 리스트를 가리키던 행의 ID(캠페인 연결 `campaign_lists.id`, 리스트 역할 자식 행, 뽑기 기록)를 휴지통 테이블에 복사하고 구독 행(구독자 ID·상태·meta·시각)을 `axm_deleted_list_subs`에 복사한 뒤 **upstream의 `delete-lists`를 그대로 실행**한다. 리스트에 「삭제됨」 표시를 두는 soft delete가 아니다 — 리스트를 읽는 upstream 쿼리 전부(목록·구독자 조회·캠페인·공개 구독 폼·동적 리스트·발송 엔진)에 조건을 넣어야 하고 빠뜨리면 지운 리스트로 메일이 나가기 때문이다. 그래서 지운 직후의 동작(캠페인·폼·역할에서 사라짐, 동적 리스트의 제외 리스트 삭제 거절 400)은 이전과 같다.

- **복원** `POST /api/lists/trash/:id/restore`: 같은 ID·UUID로 리스트 행을 다시 넣고, 아직 있는 구독자의 구독 행(상태·meta·시각 그대로), 캠페인 연결(`list_id`가 NULL로 남은 그 행; 그사이 같은 캠페인에 같은 리스트가 다시 붙었으면 건너뜀), 리스트 역할 자식 행(`.8` 트리거가 먼저 붙인 팀 역할 행은 그대로), 뽑기 기록과 그 리스트를 원본으로 한 뽑기·제외 캠페인 기록을 되살린다. 구독 행을 먼저 넣고 뽑기 기록을 나중에 연결해, 이미 수신거부였던 행이 원본 리스트로 다시 전파되지 않는다.
- **못 되살리는 것**: 삭제~복원 사이에 지워진 구독자(휴지통의 구독 행은 `subscribers`에 `ON DELETE CASCADE`라 구독자 삭제·본인 삭제 요청 때 같이 빠진다 — 휴지통이 개인정보를 붙잡지 않는다), 삭제~복원 사이에 같은 캠페인에 다른 리스트가 붙어 생긴 충돌, 삭제된 리스트 역할(부모) 행. 뽑기로 만든 리스트를 지울 때 `.7` 트리거가 남기는 `axm_list_draw_campaigns` 행은 복원 뒤에도 남는다(제외가 유지될 뿐 해가 없음). 이메일 등 구독자 정보는 휴지통에 복사하지 않는다(ID만).
- **보관 14일**(`core.TrashDays`). 지나면 하루 한 번 도는 정리 작업이 스냅샷을 지우고 `list.purge`(system)를 기록한다. 「지금 완전 삭제」 버튼은 없다.
- **권한**: 휴지통 보기·복원은 `lists:manage_all`을 가진 사람 또는 그 리스트를 지운 본인.
- **실행 중·일시정지·예약 상태의 캠페인이 보내는 리스트의 삭제는 409로 거절**한다. 여러 건 삭제 중 하나라도 걸리면 전체가 거절된다(아무것도 지워지지 않는다).
- 여러 건 「전체 선택」 삭제의 확인창은 `GET /api/lists/delete-preview?query=`로 삭제가 실제로 지울 리스트(같은 검색·같은 권한, `axm-trash-resolve-lists`)를 받아 이름을 보이고 그 개수를 입력받는다(`TestListsDeletePreviewMatchesDelete`).
- **인원 N명 이상 삭제 제한은 두지 않았다**: 권한을 넓게 주는 운영과 어긋나고, 휴지통이 있으면 더해 주는 것이 거의 없다.
- `TrashLists`는 복사된 ID가 하나도 없으면 삭제를 실행하지 않는다. `delete-lists`는 ID 배열이 비면 「조건에 맞는 전체」로 읽기 때문이다(개발 중 이 경로로 전체 삭제가 일어날 뻔한 버그를 고쳤다. `TestTrashNeverDeletesEverything`가 ID 없음·없는 ID·결과 없는 검색 삭제가 아무것도 지우지 않는지 확인하며, 두 방어 줄을 빼면 실패한다).

**화면**: 삭제 확인창이 리스트 이름(여러 건은 리스트 개수)을 입력해야 삭제 버튼이 켜지는 창으로 바뀌었다(서버는 입력을 강제하지 않는다 — API 자동화가 깨지지 않게, 보호는 휴지통이 맡는다). 지우는 사람의 팀이 아닌 팀 태그의 리스트면 붉은 경고(여러 건이면 개수와 팀 이름)를 맨 위에 보인다. 리스트 화면의 「휴지통 →」에서 휴지통 화면(`/lists/trash`)으로 들어간다.

### 측정 (로컬 Postgres 17, 합성 구독 행)

| 구독 행 수 | 휴지통으로 삭제 | 복원 |
|---|---|---|
| 10만 | 3.5초 | 9.9초 |
| 100만 | 53초 | 2분 15초 |

복원이 느린 것은 `subscriber_lists`의 행 트리거(`axm_block_subscription`, `axm_guard_dynamic_subscription`)가 행마다 돌기 때문이다. 100만 행 리스트의 복원은 프록시 시간 제한(예: 5분)에는 안 걸리지만 길다. 그보다 큰 리스트는 이 방식을 다시 검토한다.

### 마이그레이션, 백업 권한, 되돌리기

- `.10`: 테이블 `axm_audit_log`와 시퀀스 `axm_audit_log_id_seq`, 인덱스 4개. `.11`: 테이블 `axm_deleted_lists`, `axm_deleted_list_subs`, 인덱스 2개. **새 테이블 3개·시퀀스 1개**다. 운영 백업 역할 `newsletter_backup`은 기본 권한으로 읽지만, 교체 뒤 「못 읽는 테이블·시퀀스 0개」를 확인하고 백업을 1회 돌린다(위 「Go·DB 변경 규칙」).
- 새 설치(`--install`)와 `.9` DB에서 `--upgrade --yes`(두 번)로 확인했다. 새 설치와 업그레이드 모두 `audit` 12열·인덱스 5개, 휴지통 테이블 2개·인덱스 4개.
- **롤백**: `v6.2.0-axm.5` 이하 이미지는 `.11`을 기록으로 보고 upgrade 없이 뜬다. 그 이미지는 휴지통과 감사 기록을 모르므로, **되돌린 동안의 리스트 삭제는 휴지통 없이 예전처럼 바로 지워지고 기록도 남지 않는다.** 테이블과 이미 쌓인 휴지통·기록은 DB에 남는다. 휴지통의 구독 행은 구독자 삭제 때 같이 빠진다. 다시 이 이미지로 올 때 14일이 지난 휴지통 행은 첫 정리 작업에서 지워진다.
- upstream을 따라갈 때: `lists.go`의 `DeleteList`/`DeleteLists`·`CreateList`·`UpdateList`, `subscribers.go`·`bounce.go`·`maintenance.go`·`import.go`·`campaigns.go`·`roles.go`·`users.go`·`settings.go`·`axm_teams.go`의 `a.audit…` 한 줄들, `init.go`의 정리 작업·`PostCB` 훅, `handlers.go`의 라우트 4줄에 포크 줄이 있다.

### 운영 반영 때

릴리스 태그·dev·운영 이미지 교체는 이 변경에 포함되지 않고 따로 승인한다. 교체 = `--upgrade` = `.10`·`.11`. 교체 전 실행 중·예약 캠페인이 없는지 확인하고(새 이미지끼리의 재배포는 괜찮다) DB 백업 → 교체 → 「못 읽는 테이블·시퀀스 0개」 확인 → 백업 1회.

## 구독자 목록의 추가 정보 열 (LST-15)

구독자 목록은 리스트의 **열 묶음**에 든 추가 정보 항목을 이름 열 뒤에 열로 보여 준다(LST-15). 묶음은 두 가지다(LST-17).

- **기본 묶음**(코드 고정, 화면에서 고치거나 지울 수 없음): `internal/core/axm_column_presets.go`의 `ColumnPresets`. `creator`(`country`, `follower`), `b2b`(`company`, `brand`, `title`, `industry`, `mail_status`, `owner` — 공유 드라이브 광고주 DB 시트 5개의 공통 열에 맞춤). 묶음의 열은 표준 추가 정보 사전(LST-18)에 있는 이름만 쓴다(시험이 확인한다). 이름은 i18n의 `lists.preset.<id>`다.
- **직접 만든 묶음**: 테이블 `axm_column_presets`(`id`, `name`, `columns TEXT[]`, 이름 소문자 유일 인덱스), 리스트에는 `u<id>`로 저장한다. 이름 1–40자(대소문자 무시 중복 금지, 기본 묶음의 한·영 이름과도 겹치지 않음), 항목 1–8개(중복 금지, 순서 = 표시 순서, 표준 사전에 없는 이름도 허용), 최대 50개. 묶음을 고치면 그 묶음을 쓰는 모든 리스트의 화면이 바로 바뀐다.
- **권한**: 조회(`GET /api/lists/presets`)는 로그인한 누구나(쓰는 리스트 수 포함). 만들기·고치기·삭제(`POST/PUT/DELETE /api/lists/presets[/:id]`)는 `lists:manage_all`. 리스트에 묶음을 고르는 권한은 리스트 수정과 같다. 쓰는 리스트의 **이름**은 `lists:manage_all`이 있는 사람에게만 내려 준다(다른 팀 리스트 이름을 팀원이 읽지 못하게). 화면은 리스트 메뉴 아래 「열 묶음」(`/admin/lists/presets`)이고 권한이 없으면 읽기 전용이다.
- **삭제**: 그 묶음을 쓰던 리스트는 한 트랜잭션으로 기본 묶음(`creator`)이 된다. 확인 창에 리스트 수와 이름(5개까지)이 나온다. 구독자 데이터는 건드리지 않는다. 저장된 `u<id>`가 가리키는 묶음이 없어도(삭제와 저장이 겹친 경우) 화면은 기본 묶음으로 보이고, 새 동적 리스트는 기본 묶음을 이어받는다.
- 새 리스트는 기본 묶음, 새 동적 리스트는 첫 기준 리스트의 묶음을 이어받는다(리스트 만들기 화면에 안내 문구가 나온다). 뽑아 만든 리스트(LST-23)는 원본의 묶음 ID를 그대로 가져간다. 리스트를 고르지 않은 전체 구독자 화면은 기본 묶음을 쓴다.
- 다른 사용자가 묶음을 고친 직후에는 새로 고침 전까지 옛 열이 보인다(`/api/config`를 앱 시작 때 한 번 읽는다).

**열이 많을 때(1440px)**: 추가 정보 열이 3개 이상이면 수정일, 5개 이상이면 생성일도 숨긴다(데스크톱 표만, 구독자를 열면 보임. 정렬이 숨겨진 열이면 기본 정렬로 돌아간다). 4개 이상이면 열 최대 너비 9.5rem, 5개 이상이면 8rem, 열 사이 간격과 머리글 깔때기 단추를 좁히고 리스트 수 열을 뺀다(리스트 이름은 이메일 아래 태그로 계속 보인다). 그래도 넘치면 표 안에서만 옆으로 움직이고 줄 끝 단추(내려받기·편집·삭제)는 오른쪽에 고정된다. 합성 데이터로 잰 결과(스크롤바가 15px 차지하는 1440px 화면, 한글·영문 값, 긴 이메일, 긴 리스트 이름 태그): `b2b` 6열이 가장 좁게 줄었을 때 1003–1030px로 상자 1110px보다 80px 이상 작다. 브라우저 시험이 이 여유(40px 이상)를 글꼴과 상관없이 확인한다. 모든 칸에 아주 긴 값이 들어가면 넘쳐 표 안에서 스크롤한다(단추 열은 고정).

- 열은 구독자 목록 API가 이미 내려 주는 `attribs`를 화면에서 보여 주는 것이라 목록을 여는 요청은 그대로다. 값이 없으면 —, 긴 값은 한 줄로 자르고 ‘더 보기’로 펼치며, 리스트 값은 쉼표로 잇고, 중첩 값은 JSON 한 줄로 보여 준다. 숫자는 저장된 그대로다.
- 정렬: `GET /api/subscribers`의 `order_by=attribs.<항목>`. `axm_to_number()`로 숫자로 읽히는 값이 숫자 순으로 먼저, 그다음 글자 값, 값이 없는 구독자는 오름·내림 모두 맨 뒤다. 항목 이름은 인용된 리터럴로만 쿼리에 들어간다.
- 조건: `attrib_filter`에 동적 리스트 조건과 같은 형식의 JSON 배열(1–20개, 모두 만족)을 준다. `axm_filter_match()`가 평가하므로 판정이 동적 리스트와 같고, SQL이 아니어서 `subscribers:sql_query` 권한이 필요 없다. 구독자 조회·내보내기와 조건으로 하는 삭제·차단·리스트 관리(`/api/subscribers/query/*`)가 모두 같은 조건을 받는다. `all=true`이면 다른 조건과 함께 무시한다.
- 내보내기: `attrib_col=<항목>`(20개까지)을 주면 기존 7개 열 뒤에 그 항목을 각각 열로 붙인다. 기존 열과 이름이 같으면 `attributes.<항목>`으로 적고, `=`·`@`로 시작하거나 숫자가 아닌데 `+`·`-`로 시작하는 값에는 작은따옴표를 붙여 스프레드시트가 수식으로 실행하지 않게 한다. `attrib_col`이 없으면 파일은 이전과 같다.
- 390px에서는 구독자 한 명이 카드 하나이고 본문이 화면 폭을 넘지 않는다.

정렬과 조건은 인덱스 없이 리스트 구성원을 훑는다. 합성 구독자 40만 명(로컬 Postgres 17, 병렬 작업자 2)에서 열 정렬 약 0.5초, 조건 1개 약 0.4초, 조건 2개와 정렬 약 1.9초였고, 목록을 그냥 여는 시간(약 0.1초)은 변하지 않는다. 운영 DB에서는 재지 않았다.

마이그레이션 `v6.2.1-axm.5`는 `lists.axm_preset TEXT NOT NULL DEFAULT 'creator'` 열 하나를 더한다. 새 테이블·시퀀스가 없으므로 백업 역할에 줄 권한은 없다. 기본값이 있는 열이라 이 열을 모르는 이전 이미지(공식 v6.2.0 포함)의 리스트 생성도 그대로 동작하고, 그 이미지들은 이 열을 읽지 않는다.

마이그레이션 `v6.2.1-axm.12`(LST-17)는 테이블 `axm_column_presets`와 시퀀스 `axm_column_presets_id_seq`, 유일 인덱스 `idx_axm_column_presets_name` 하나를 `IF NOT EXISTS`로 만든다(두 번 실행해도 안전). `lists`는 바뀌지 않는다. **백업 역할**: 운영 DB에는 2026-11-13부터 `postgres`가 만든 테이블·시퀀스에 SELECT 기본 권한이 걸려 있어 수동 GRANT는 필요 없을 것으로 본다. 그래도 이미지 교체 뒤 「읽을 수 없는 테이블·시퀀스 0개」를 조회하고 백업을 1회 돌린다. **이전 이미지(axm.5 이하)로 되돌릴 때**: 조회·발송·구독자 화면은 정상이고 열은 크리에이터로 보이지만, 리스트의 묶음이 `b2b`나 `u<id>`이면 그 이미지에서 리스트를 저장할 때 「알 수 없는 열 묶음입니다」로 거절된다(이전 이미지의 리스트 편집 화면이 현재 묶음 ID를 그대로 보내기 때문). 오래 되돌려 쓸 때는 `UPDATE lists SET axm_preset = 'creator' WHERE axm_preset <> 'creator'`를 먼저 한다.
## 캠페인 발송 기록 (LST-19)

발송 한도·반응 구간 설계(LST-16)의 1단계다. 모든 캠페인 발송을 「누구에게·어느 캠페인을·언제」 한 행씩 `axm_campaign_sends`에 남기고, 열람·클릭이 들어오면 그 행에 표시한다. 화면과 API는 바뀌지 않았고, 발송 엔진이 수신자를 읽는 순서와 발송 수 제한 동작도 그대로다. 하루 한도와 반응 구간(2단계 이후)은 이 기록을 읽기만 한다. 캠페인을 이어 보낼 때 이 기록으로 이미 받은 사람을 가려내는 동작은 LST-20에서 더했다(아래 「발송 중 재시작·일시정지 뒤 이어 보내기」).

### 무엇을 기록하나

- 한 행은 메신저가 받아 준 캠페인 메시지 하나다. `(campaign_id, subscriber_id)`가 기본 키라서 같은 캠페인의 같은 사람은 한 행이고, 다시 기록해도 처음 기록(처음 보낸 시각)이 남는다.
- 워커가 메신저에 넘기는 데 성공한 직후에만 기록한다. 그래서 **기록이 있으면 보낸 것**이다. 반대로 보냈는데 기록이 없는 일은 있을 수 있다. 앱이 강제 종료되는 순간 아직 DB에 쓰이지 않은 기록은 사라지고, 아래의 기록 실패 때도 그렇다. 종료 신호(SIGTERM)를 받으면 남은 기록을 쓰고 내려간다(LST-20). 플랫폼이 그럴 시간을 주지 않으면 강제 종료와 같다.
- 캠페인 실행으로 나간 메시지만 기록한다. 테스트 발송·미리보기·옵트인 확인·트랜잭션·알림 메일은 기록하지 않는다. 메신저 종류(email, postback 등)와 추적 설정은 가리지 않는다.
- `sent_at`은 메신저가 돌려준 시각이다. 기록을 모아 쓰느라 늦어진 만큼을 빼서 DB 시계로 적으므로 `opened_at`·`clicked_at`과 바로 뺄 수 있다.

| 열 | 뜻 |
|---|---|
| `sent_at` | 보낸 시각 |
| `opened_at`, `last_opened_at`, `open_count` | 처음·마지막 열람 시각과 열람 픽셀 요청 수 |
| `open_kind`, `open_kinds` | 처음 열람 요청의 접속 프로그램 분류, 지금까지 본 모든 분류의 비트(`1 << 분류`) |
| `clicked_at`, `last_clicked_at`, `click_count` | 처음·마지막 클릭 시각과 추적 링크 요청 수 |
| `click_kind`, `click_kinds` | 클릭 요청의 분류(위와 같은 방식) |

열람·클릭 열은 첫 요청이 오기 전까지 NULL이다. 「보낸 뒤 경과 시간」은 `opened_at - sent_at`으로 계산하고 따로 저장하지 않는다.

### 접속 프로그램 분류와 개인정보

열람 픽셀과 추적 링크 요청의 user-agent를 `cmd/axm_agent.go`가 요청 시점에 분류해 숫자만 저장한다. **user-agent 원문과 IP는 저장하지 않는다.** 분류는 「어떤 프로그램이 요청했나」일 뿐 사람이 읽었는지의 판정이 아니다. 판정 기준은 캠페인 2~3회의 분포(분류별 비율, 보낸 직후 열람 비율, 분류별 클릭률)를 본 뒤 정한다(LST-16 결정 D6).

| 값 | 분류 | 판별 |
|---|---|---|
| 0 | 없음 | user-agent가 비어 있음 |
| 1 | 브라우저 | `Mozilla/…`에 브라우저 엔진 이름이 있음. 메일 앱의 웹뷰 포함 |
| 2 | Apple 대리 | user-agent가 정확히 `Mozilla/5.0` (Apple 메일 개인정보 보호가 미리 받을 때 보낸다고 알려진 값) |
| 3 | Gmail 대리 | `GoogleImageProxy` |
| 4 | 그 밖의 메일 대리 | `YahooMailProxy` |
| 5 | 메일 프로그램 | Outlook, Thunderbird 등이 직접 요청 |
| 6 | 자동 | 스크립트·크롤러·링크 미리보기·이름을 밝힌 보안 스캐너, 미리 받기 헤더(`Purpose`·`Sec-Purpose` 등)가 붙은 요청 |
| 7 | 기타 | 위 어디에도 맞지 않음 |

- 숫자는 저장된 데이터이므로 바꾸지 않는다. 분류를 늘릴 때는 새 번호(14까지)를 쓴다.
- 브라우저인 척하는 보안 스캐너와, Apple 대리가 `Mozilla/5.0` 대신 다른 값을 보내는 경우는 가려내지 못한다. 그래서 횟수와 시각도 함께 남긴다.
- `privacy.individual_tracking`이 꺼져 있으면 요청에 구독자가 없으므로 표시하지 않는다(발송 기록 자체는 남는다). `privacy.disable_tracking`이면 열람·클릭 자체가 기록되지 않는다.
- 구독자를 삭제하면(관리 화면, 본인 삭제 요청) 그 사람의 발송 기록도 함께 지워진다. 캠페인을 삭제하면 그 캠페인의 기록도 지워진다.
- 구독자 본인 데이터 내보내기에는 아직 발송 기록이 들어가지 않는다(기존 항목: 프로필·구독·열람·클릭).
- 표시가 실패해도 열람 픽셀과 링크 이동은 그대로 응답하고, 기존 `campaign_views`·`link_clicks` 기록도 그대로 쌓인다. 발송 기록이 없는 메시지(이 기능 이전에 보낸 캠페인 등)의 열람·클릭은 기존 테이블에만 남고 발송 기록 행을 새로 만들지 않는다.

### 발송을 막지 않는 방식

워커는 기록을 큐(20,000건)에 넣기만 하고 기다리지 않는다. 전담 고루틴 하나가 쌓인 만큼(최대 500건)을 한 문장으로 쓴다. 느리게 보낼 때는 한 건씩 바로 쓴다. 기록이 20ms 안에 연달아 들어오면 20ms에 한 번만 묶어서 쓴다. 메시지마다 DB를 한 번씩 왕복하면 초당 수천 통을 보낼 때 발송 속도가 약 5% 줄어드는 것을 측정했기 때문이다. 운영 속도(초당 10통)에서는 모든 기록이 바로 쓰인다.

- 쓰기가 실패하면 1초·3초·10초 뒤 다시 시도하고, 그래도 안 되면 그 묶음을 버리고 `error recording campaign sends: … dropped N send records of campaigns [ID…]`를 로그에 남긴다. 메시지는 이미 나갔다.
- DB가 오래 멈춰 큐가 가득 차면 새 기록을 버리고 `queue is full` 로그를 남긴다(처음과 1,000건마다).
- 설정 저장으로 앱이 다시 뜰 때와 종료 신호를 받았을 때는 남은 기록을 1.5초까지 기다려 쓴 뒤 DB를 닫는다.
- 캠페인을 이어 보낼 때(재시작·재개)는 반대로 이 기록을 읽는다(LST-20). 읽지 못하면 그 캠페인은 시작하지 않고 5초마다 다시 시도한다. 누가 받았는지 모르는 채로 보내지 않기 위해서다. 테이블이 아예 없으면(앱이 떠 있는 동안 지운 경우) 가려낼 기록도 없으므로 그대로 보낸다.
- 캠페인이 「완료」가 되면 `campaign (이름) send records: N recorded, N sent, N to send`를 로그에 남긴다.

### 보존

발송 기록은 **12개월** 보존한다(LST-16 결정 D10). 기동 1분 뒤와 매일 18:30(서버 시각. 운영은 UTC이므로 한국 시각 03:30)에 12개월이 지난 행을 20,000행씩 지우고, 지운 것이 있으면 `deleted N campaign send records older than 12 months`를 로그에 남긴다. 보존 기간은 코드 상수(`core.SendRetentionMonths`)다. **LST-72: 다시 보내지 않으려고 필요한 기록은 12개월이 지나도 지우지 않는다.** 끝나지 않은 캠페인(`finished`·`cancelled`가 아닌 것: 초안·예약·발송 중·일시정지)의 기록 중 체크포인트(`campaigns.last_subscriber_id`)보다 큰 구독자 ID의 것이다. 이어 보내는 발송기는 체크포인트부터 읽으며 그 위에서 이미 받은 사람을 이 기록(`axm-get-campaign-sent-ids`)으로 빼는데, 지우면 그 사람은 다시 대상이 되고 삭제 집계(캠페인별 건수)로는 누구인지 알 수 없기 때문이다(LST-67 Also noticed). 체크포인트 이하의 기록은 발송기가 다시 읽지 않으니 기한이 지나면 지운다. 체크포인트는 올라가기만 하고 끝난 캠페인은 다시 시작할 수 없으므로(`UpdateCampaignStatus`) 지우는 문장이 읽는 상태가 그 뒤 바뀌어도 필요한 기록이 지워지지 않는다. 그 전제를 지키려고 발송기 자신의 상태 쓰기(오류 자동 일시정지·종료·알 수 없는 메신저 취소)는 `axm-sender-campaign-status`로 한다: 캠페인이 `running`·`scheduled`일 때만 쓴다. 전에는 운영자의 취소와 오류 자동 일시정지가 겹치면 `cancelled`가 `paused`로 덮여 되살릴 수 있었고, 그 사이 기록이 정리되면 재개가 같은 사람에게 다시 보냈다(리뷰에서 재현). 캠페인이 끝나거나 취소되면 남은 기록도 다음 정리에 지운다. 이 보존 때문에 12개월 넘게 멈춰 있는 일시정지 캠페인은 그 기록이 남아 삭제가 막힌 채(`axm-delete-campaigns-guarded`의 `sent`·`sending`)다 — 끝내거나 취소하면 풀린다. 마이그레이션·스키마 변경은 없다(`queries/axm_sends.sql`의 `axm-delete-campaign-sends` 한 문장). 시험 `TestSendRecordRetentionKeepsWhatAResumeNeeds`(상태·체크포인트별 보존), `TestResumeAfterRetentionSendsNobodyTwice`(실제 발송기, 고치기 전 코드에서는 5명이 두 번 받는다). `v6.2.1-axm.19`는 집계 테이블을 만든다. `v6.2.1-axm.20`의 삭제 트리거부터 보존기간 정리와 구독자 삭제 모두에서 수신자 식별 정보 없이 캠페인별 삭제 건수만 같은 트랜잭션에 보존한다. 발송을 확정한 후속 발송 기록이 남아 있으면 그 기록으로 배달 건수를 센다. 캠페인을 삭제하면 이 집계도 삭제된다. 기존 `campaign_views`·`link_clicks`는 이 작업이 건드리지 않는다. 그 둘은 설정 → 유지보수의 기존 삭제 기능을 그대로 쓴다.

### 크기와 시간

구독자 40만 명·발송 기록 1,500만 행 합성 데이터(PostgreSQL 18.6, shared_buffers 128MB, 로컬 컨테이너)에서 잰 값이다. 측정 SQL과 출력은 LST-19 보고서 폴더의 `bench/`에 있다.

| 작업 | 시간 |
|---|---|
| 발송 기록 1건 쓰기 / 500건 한 문장 | 0.1 ms / 5 ms |
| 열람·클릭 표시 1건 | 0.15 ms |
| 12개월 지난 38만 행 삭제 (2만 행씩) | 0.33 초 |
| 보존 정리 문장 하나가 표 전체를 읽어야 할 때 (최악) | 0.95 초 |
| 구독자 1명 삭제의 연쇄 삭제 / 캠페인 1개(10만 행) | 1.5 ms / 34 ms |
| 최근 24시간 발송 수 세기 (BRIN) | 18~28 ms |

발송 속도는 같은 데이터 위에서 운영 이미지(v6.2.0-axm.3)와 번갈아 쟀다. 운영 설정(초당 10통)에서는 1,200통에 둘 다 119.8초였고, 제한을 푼 최대 속도(초당 약 2,500통)에서는 20,000통씩 9쌍의 평균이 2,457통/초와 2,458통/초였다.

1,500만 행의 크기는 본체 1.1GB, 색인 1.4GB로 합계 2.5GB(1행 약 173바이트)였다. 하루 1만 통이면 1년에 약 0.6GB, 하루 7만 통이면 약 4.2GB이다. 12개월 보존이라 보통은 그 이상 늘지 않는다. 다만 끝나지 않은 캠페인(일시정지·예약·발송 중·초안)의 체크포인트 위 기록은 LST-72부터 12개월이 지나도 남으므로(위 보존 절), 12개월 넘게 멈춰 둔 캠페인이 있으면 그 수신 인원만큼 더 늘 수 있다. 끝내거나 취소하면 다음 정리에 지운다.

### 빠진 수신자 찾기

발송 도중 앱이 내려가면 읽어 둔 수신자가 보내지지 않은 채 캠페인이 「완료」로 끝나던 결함(LST-16에서 확인)은 LST-20에서 고쳤다. 아래 조회는 그 밖의 이유로 받지 못한 사람을 찾는 데 쓴다. 메신저가 거절한 수신자와 본문 렌더링 오류로 건너뛴 수신자가 나온다. 완료 로그의 `recorded`가 `to send`보다 작으면 돌려 본다. `:id`는 캠페인 번호다.

```sql
WITH target AS (
    SELECT sl.subscriber_id AS id FROM campaign_lists cl
    JOIN lists l ON l.id = cl.list_id AND l.axm_filter IS NULL
    JOIN subscriber_lists sl ON sl.list_id = l.id
    JOIN subscribers s ON s.id = sl.subscriber_id AND s.status != 'blocklisted'
    WHERE cl.campaign_id = :id
        AND CASE WHEN l.optin = 'double' THEN sl.status = 'confirmed' ELSE sl.status != 'unsubscribed' END
    UNION
    SELECT m.subscriber_id FROM campaign_lists cl
    JOIN lists l ON l.id = cl.list_id AND l.axm_filter IS NOT NULL
    CROSS JOIN LATERAL axm_dynamic_list_members(l.id) m
    WHERE cl.campaign_id = :id
)
SELECT t.id FROM target t
WHERE t.id <= (SELECT max_subscriber_id FROM campaigns WHERE id = :id)
    AND NOT EXISTS (SELECT 1 FROM axm_campaign_sends x WHERE x.campaign_id = :id AND x.subscriber_id = t.id)
ORDER BY t.id;
```

- 대상은 조회하는 시점의 리스트 구성원이다. 캠페인이 끝난 뒤 리스트에 들어온 기존 구독자, 메신저가 거절한 수신자, 본문 렌더링 오류로 건너뛴 수신자도 결과에 나온다. 옵트인 캠페인에는 맞지 않는다.
- 캠페인의 `sent` 값은 메시지 수이고 사람 단위의 기준은 발송 기록이다. LST-20부터는 강제 종료로 저장되지 못한 수를 다시 시작할 때 발송 기록 수로 메우고, 마지막 묶음이 두 번 더해지던 일도 없어졌다. 강제 종료 뒤 두 번 받은 사람이 있으면 `sent`가 그만큼 대상 수보다 클 수 있다.
- 같은 조회가 `cmd/axm_sends_db_test.go`의 `sendGapSQL`에 있고, 재시작·일시정지 뒤 결과가 0명인지를 그 시험들이 확인한다.
- LST-127부터 본문 오류로 건너뛴 사람과 메일 서버가 거절한 사람의 **수와 사유**는 캠페인 화면의 「발송 중 빠진 사람」 알림(감사 기록 `campaign.send_skips`)에 나온다. 누구인지는 이 조회로 찾는다.

### 마이그레이션, 백업 권한, 되돌리기

마이그레이션 **`v6.2.1-axm.6`**은 `axm_campaign_sends` 테이블과 색인 세 개(기본 키, `(subscriber_id, sent_at DESC)`, `sent_at` BRIN)만 추가한다. BRIN 색인은 48kB로 작고 최근 구간 조회에는 계속 잘 듣는다. 오래된 구간은 지워진 자리에 새 행이 들어가면서 점점 무뎌져, 보존 정리가 길게는 표 전체를 읽게 된다(위 표의 최악 값). 하루 한 번 도는 작업이라 그대로 두었다. 기존 테이블·열·함수·데이터는 바꾸지 않고 시퀀스도 만들지 않는다. `schema.sql`의 같은 블록과 글자 단위로 같다. `schema.sql`은 그 앞에서 테이블을 지우므로, `--idempotent` 없이 다시 설치하면 다른 테이블처럼 발송 기록도 비워진다. 이미 보낸 캠페인(운영의 캠페인 45 포함)은 소급해 넣지 않는다(LST-16 결정 D9).

**이미지 교체 뒤 DB 소유자가 다음을 실행해야 백업이 실패하지 않는다.** 새 테이블이라 백업 역할에 권한이 없다.

```sql
GRANT SELECT ON TABLE public.axm_campaign_sends TO newsletter_backup;
-- 확인: t가 나와야 한다.
SELECT has_table_privilege('newsletter_backup', 'public.axm_campaign_sends', 'SELECT');
```

그 뒤 백업 작업(listmonk-backup-cron)을 한 번 돌려 성공을 확인한다. 운영에는 2026-11-13 `v6.2.0-axm.4` 교체 때 이 GRANT와 기본 권한(위 「릴리스 기록」)을 함께 적용했다. 기본 권한이 이미 있는 DB라면 GRANT 없이 확인 조회만 `t`인지 본다. 교체 순서는 다른 마이그레이션과 같다: **발송·가져오기 중지 확인 → DB 백업 → 새 이미지 기동(`--upgrade --yes`) → 위 GRANT와 확인 → 백업 1회**.

이전 포크 이미지(`v6.2.0-axm.3` 이하)나 공식 v6.2.0으로 되돌리면 더 높은 마이그레이션 기록을 보고 upgrade 없이 뜬다. 테이블은 남지만 그 이미지들은 쓰지도 읽지도 않으므로, 되돌린 동안 나간 캠페인은 발송 기록이 없다. 테이블을 지우려면 `DROP TABLE axm_campaign_sends`이고, 다시 이 이미지로 올 때는 기록 번호가 이미 `.6`이라 `--upgrade`가 테이블을 만들지 않으므로 마이그레이션의 SQL을 직접 실행해야 한다.

## 발송 중 재시작·일시정지 뒤 이어 보내기 (LST-20)

**upstream 동작을 바꾼 변경이다.** 발송 엔진(`internal/manager`)이 캠페인의 진행 위치를 저장하는 방식과 앱이 내려가는 방식을 바꿨다. 화면, API, 설정, DB 구조(테이블·열·마이그레이션)는 바뀌지 않았다.

### 고친 결함

upstream은 수신자를 한 묶음(기본 1,000명) 읽는 순간 `campaigns.last_subscriber_id`를 그 묶음의 끝으로 올렸다. 읽은 뒤 보내기 전에 앱이 내려가면(강제 종료, 재배포의 SIGTERM, 관리 화면의 재시작) 다시 뜬 앱은 그다음부터 읽으므로, 읽어 두고 못 보낸 수신자를 건너뛴 채 캠페인을 「완료」로 끝냈다. 오류도 알림도 없었다. LST-16의 재현: 발송 수 제한 30초에 5통, 12명 리스트에서 5명만 받고 완료. LST-19의 재현: 3,000명 중 150~200명이 빠진 채 완료.

같은 원인으로 생기던 두 가지도 함께 고쳐졌다.

- 묶음을 읽은 뒤 한 통도 나가기 전에 일시정지하면, 재개했을 때 그 묶음을 건너뛰었다.
- 워커 둘이 「마지막으로 보낸 ID」를 동시에 고치면 낮은 값이 남아, 일시정지 뒤 재개 때 한 명이 두 번 받을 수 있었다.

### 바뀐 동작

1. **읽기 위치는 메모리에 둔다.** `next-campaign-subscribers`와 `next-campaign-subscribers-dynamic`은 더 이상 `last_subscriber_id`를 고치지 않는다. 엔진이 이번 실행에서 어디까지 읽었는지를 기억하고 그 뒤부터 읽는다(`Store.NextSubscribers`에 인자 `lastSubID` 추가).
2. **`last_subscriber_id`는 「여기까지는 끝났다」는 뜻이다.** 보낸 순서대로, 앞에 처리 중인 메시지가 없는 데까지만 올라간다. 메신저가 거절한 메시지는 그 뒤 메시지가 나가면 지나간다(upstream도 다시 보내지 않았다). 맨 끝에서 연달아 실패한 메시지는 지나가지 않으므로, 오류가 많아 스스로 일시정지한 캠페인을 재개하면 그 수신자들에게 다시 시도한다. 일시정지나 종료로 보내지 않고 버린 메시지는 끝난 것으로 치지 않는다. 구현은 `internal/manager/progress.go`다.
3. **저장 시점.** 보내는 동안 1초마다, 캠페인이 멈추거나 끝날 때, 앱이 내려갈 때 `last_subscriber_id`와 보낸 수(`sent`)를 함께 저장한다. 기존 쿼리 `update-campaign-counts`를 그대로 쓴다.
4. **이어 보낼 때 이미 받은 사람을 뺀다.** 캠페인을 다시 집으면 `last_subscriber_id` 다음부터 읽고, 그 위쪽에서 발송 기록(`axm_campaign_sends`)이 있는 구독자는 건너뛴다. 워커 여럿이 보내면 뒤쪽 메시지가 먼저 나가 있을 수 있기 때문이다. 이때 로그에 `campaign (이름) continues after subscriber N. M subscribers above it were already sent and are left out`이 남는다.
5. **한 번에 한 인스턴스만 캠페인을 보낸다.** 읽기 위치를 DB에서 나눠 쓰지 않으므로, 두 인스턴스가 같은 캠페인을 처리하면 같은 사람에게 두 번 보낸다. 재배포 때는 새 컨테이너가 뜬 뒤에 이전 컨테이너가 내려가므로 실제로 겹친다. 그래서 캠페인을 처리하는 인스턴스는 Postgres 세션 잠금(`pg_try_advisory_lock(4282445, hashtext(current_schema()))`)을 잡는다. 못 잡은 인스턴스는 `another instance is sending campaigns. this one starts when that one stops`를 남기고 5초마다 다시 시도하다가, 잡으면 `this instance sends campaigns now`를 남기고 이어 보낸다. 잠금은 연결에 붙어 있어 앱이 어떻게 죽든 Postgres가 풀어 준다. 잠금을 잡은 연결이 끊기면 그 인스턴스는 처리 중이던 캠페인을 멈추고, 잠금을 다시 잡은 뒤 이어 보낸다. 트랜잭션 메일·알림·옵트인 메일은 잠금과 무관하게 모든 인스턴스가 보낸다. `passive` 인스턴스는 잠금을 잡지 않는다.
6. **SIGTERM과 Ctrl+C를 받으면 정리하고 내려간다.** 전에는 신호를 받는 즉시 프로세스가 끝났다(종료 코드 2). 이제 설정 저장 때의 재시작과 같은 정리 절차를 거치고 종료 코드 0으로 끝난다. 최대 8초다. 캠페인 관리자(`Manager.Close`)는 새 메시지를 메신저에 넘기지 않고, 넘긴 메시지가 끝나기를 5초까지 기다리고, 발송 기록·진행 위치·보낸 수를 저장하고, 잠금을 푼다. 캠페인 상태는 「실행 중」으로 남아 다음 기동 때 이어진다. 관리 화면의 재시작(SIGHUP)도 같은 절차를 탄다. upstream은 재시작 때 정리를 3초만 기다리고 프로세스를 바꿨는데, 이 절차가 끝날 수 있도록 종료 신호와 같은 8초로 늘렸다(HTTP 서버 1초, 메시지 5초, 발송 기록 1.5초).
7. 그 밖에 엔진에서 바뀐 것. 멈춘 캠페인은 남은 수신자를 더 읽지 않는다(upstream은 끝까지 읽고 모두 버렸다). `Close`가 읽기 채널을 닫지 않는다(닫으면 종료 도중 읽기 루프가 패닉할 수 있었다). 보낸 수는 메시지를 끝난 것으로 표시하기 전에 세고, 저장할 때 한 번에 꺼내 0으로 돌린다. 그래서 캠페인 끝의 마지막 한 통이 빠지거나 마지막 묶음이 두 번 더해지던 일이 없어졌다.
8. **다시 집을 때 보낸 수를 발송 기록 수에 맞춘다.** 강제 종료된 앱은 마지막 1초 동안 센 수를 저장하지 못한다. 그대로 두면 모두 받았는데도 보낸 수가 대상 수보다 작게 끝난다. 캠페인을 다시 집을 때 `sent`가 그 캠페인의 발송 기록 수보다 작으면 기록 수로 올리고 `campaign (이름) sent count raised from A to its B send records`를 남긴다. 내리지는 않는다(기록을 못 쓴 메시지, 발송 기록이 생기기 전에 시작한 캠페인).

### 보장하는 것과 못 하는 것

- 재시작(강제 종료 포함), 재배포, 관리 화면 재시작, 일시정지·재개 뒤에 읽어 두고 못 보낸 수신자가 빠지지 않는다.
- 종료 신호로 내려간 경우와 일시정지·재개는 중복도 없다. 종료 신호의 경우 조건이 하나 있다. 그 순간 메일 서버에 넘기고 있던 메시지(많아야 워커 수)의 답이 5초 안에 와야 한다. 더 늦으면 앱은 그 메시지의 결과를 모르는 채 내려가고(`N campaign messages were still being sent when closing` 로그), 다시 뜬 뒤 한 번 더 보낸다. 관리 화면 재시작도 같다.
- 잠금 연결이 끊긴 것은 다음 조회(5초 주기) 때 알아챈다. 그 사이에 다른 인스턴스가 잠금을 잡으면 길게는 5초 동안 두 인스턴스가 같은 캠페인을 보낼 수 있다. DB 연결이 끊기는 장애와 인스턴스 둘이 동시에 떠 있는 때가 겹쳐야 생긴다.
- **강제 종료(SIGKILL, 장비 장애)는 예외가 하나 있다.** 메일 서버가 받았지만 발송 기록이 아직 DB에 쓰이지 않은 메시지는 다시 뜬 앱이 알 수 없어 한 번 더 보낸다. 기록은 보낸 뒤 20ms 안에 쓰기 시작하므로, 죽기 직전 수십 ms 동안 나간 메시지가 그 대상이다. 워커가 메시지를 몰아 보내는 도중에 죽으면 많아진다. 실제 이미지 실행에서는 운영 속도 설정(워커 2 × 초당 5통)으로 10번 강제 종료해 0통, 초당 약 50통 설정으로는 강제 종료 대부분이 0통이고 한 번에 11통·21통인 때가 있었고, 최대 속도(초당 2천 통대)에서는 한 번에 45~87통이었다. 그 순간 메일 서버에 넘기고 있던 메시지(많아야 워커 수)도 같다. 반대로 빠지는 일은 없다.
- 강제 종료 뒤에도 캠페인이 끝났을 때 보낸 수는 대상 수와 같다. 위 예외로 두 번 받은 사람이 있으면 그만큼 클 수 있다.
- 발송 기록을 쓰지 못한 메시지(DB 장애로 버린 묶음)도 같은 이유로, 그 직후에 재시작이나 재개가 겹치면 한 번 더 나갈 수 있다.
- 발송 수 제한의 창은 여전히 앱이 뜬 시각부터 센다. 재시작하면 창이 새로 열려 다음 회차가 바로 나간다(LST-16의 E). 이 변경은 그 동작을 건드리지 않았다. 하루 한도는 LST-16 2단계에서 다룬다.
- 본문 렌더링 오류로 건너뛴 수신자와 메신저가 거절한 수신자는 전처럼 다시 보내지 않는다. 캠페인 끝의 연속 실패만 재개·재시작 때 다시 시도한다.

### 운영에서 알 것

- **Railway는 기본값으로 SIGTERM 직후 SIGKILL을 보낸다**(`RAILWAY_DEPLOYMENT_DRAINING_SECONDS` 기본 0, Railway 문서 기준). 6번의 정리가 돌 시간이 없으면 강제 종료와 같아진다. 빠지는 사람은 없지만 위 예외만큼 중복이 생길 수 있다. 서비스 변수 `RAILWAY_DEPLOYMENT_DRAINING_SECONDS=10`을 주면 정리한 뒤에 내려간다. 운영 설정 변경이므로 사람이 정한다. 2026-11-13 dev 환경(Railway, 이 변수 없음)에서 400명 발송 도중 재배포했을 때는 이전 컨테이너가 종료 신호를 받고 0.02초 만에 정리를 마쳤고 400명이 한 번씩 받았다. 메일 수신기(Mailpit)가 바로 답한 경우이고, 실제 메일 서버에 넘기던 메시지가 있을 때 Railway가 얼마나 기다려 주는지는 확인하지 못했다.
- **이 변경이 든 이미지로 처음 바꿀 때와 이전 이미지로 되돌릴 때는 실행 중인 캠페인을 먼저 일시정지한다.** 이전 이미지는 잠금을 모르고 읽기 위치를 DB에서 읽는다. 새 이미지와 겹쳐 뜨는 동안 같은 캠페인을 함께 보내면 중복이 생긴다. 릴리스 절차의 「발송 중지 확인」이 이 경우를 막는다. 새 이미지끼리의 재배포는 캠페인이 실행 중이어도 된다.
- 잠금은 DB 연결 하나를 계속 잡고 있다. 세션 잠금이므로 트랜잭션 단위 풀러(PgBouncer transaction 모드)를 사이에 두면 동작하지 않는다. 운영은 Postgres에 직접 붙는다.
- 마이그레이션과 새 테이블이 없으므로 백업 역할에 줄 권한은 없다.
- 이전 이미지에서 일시정지해 둔 캠페인은 새 이미지에서 그대로 재개된다. `last_subscriber_id`를 같은 열에 같은 방향(ID 오름차순)으로 쓰기 때문이다.

### upstream을 따라갈 때

충돌이 날 수 있는 upstream 파일과 바꾼 곳이다. 모두 `AXM (LST-20)` 주석이 붙어 있다.

- `queries/campaigns.sql`: `next-campaign-subscribers`에서 `u AS (UPDATE campaigns …)`를 지우고 마지막에 `ORDER BY id`를 붙였다.
- `internal/manager/manager.go`: `Store` 인터페이스(`NextSubscribers` 인자, `GetCampaignSentIDs`, `HoldCampaignLock`, `ReleaseCampaignLock`), `Run`의 읽기 루프, `Close`, `scanCampaigns`, `worker`, `getCurrentCampaigns`.
- `internal/manager/pipe.go`: `pipe` 구조체, `newPipe`, `NextSubscribers`, `newMessage`, `cleanup`.
- `cmd/manager_store.go`, `cmd/main.go`(종료 신호), `cmd/init.go`(`awaitShutdown`, `awaitReload`의 대기 시간), `models/campaigns.go`(`LastSubscriberID`).

upstream이 이 결함을 고치면(같은 열의 뜻이 바뀔 수 있다) 이 절의 변경을 걷어 내고 upstream 방식으로 맞춘다.

### 검증

- Go·DB 시험: `internal/manager/progress_test.go`(진행 위치 계산, 저장, `Close`)와 `cmd/axm_sends_db_test.go`(실제 엔진·쿼리·Postgres). 강제 종료 뒤 재시작(진행 위치 저장 전·후), 발송 수 제한 대기 중 종료(LST-16 C·D), 한 통도 나가기 전 일시정지, `Close` 뒤 재시작, 오류로 멈춘 뒤 재개, 기록이 안 쓰인 채 강제 종료, 두 인스턴스 동시 기동, 잠금 연결 끊김, 동적 리스트 캠페인을 돌린다.
- 실제 이미지와 메일 수신기(Mailpit)로 돌린 결과는 LST-20 보고서에 있다.

## 일시정지·재개가 겹칠 때의 완료 판정 (LST-25)

LST-23 보고가 적은 발송 결함 5건을 현재 코드에서 시험으로 다시 확인한 결과다. 앞의 4건(읽는 순간 마지막 ID가 올라가 수신자가 빠짐, 워커 사이 마지막 ID 경합으로 재개 때 중복, 완료 표시가 보낸 수 증가보다 먼저, 마지막 묶음 수가 두 번 더해짐)은 LST-20이 이미 고쳤고, 회귀 시험(`cmd/axm_send_defects_db_test.go`)만 더했다. 바뀐 것은 아래 둘이다.

### 고친 결함: 일시정지 직후 재개하면 수신자를 빠뜨린 채 완료

수신자를 읽는 쿼리(`get-running-campaign`)는 `status='running'`인 캠페인만 돌려주고, 아니면 빈 결과였다. 엔진은 빈 결과를 「수신자를 다 보냈다」로 보았다. 스캔이 캠페인을 막 집은 순간 일시정지했다가 곧바로 재개하면, 읽기는 「일시정지」 상태에서 빈 결과를 받고, 끝낼 때(`cleanup`)는 다시 「실행 중」인 상태를 보고 캠페인을 `finished`로 바꾼다. 일시정지·재개를 25번 반복한 시험에서 1,500명 중 1,040명만 보내고 완료되는 경우가 나왔다. upstream에도 같은 틈이 있다(LST-20은 건드리지 않았다).

- `get-running-campaign`이 리스트를 `LEFT JOIN`한다. 실행 중인 캠페인은 리스트가 모두 지워졌어도 한 행을 돌려주고(`list_id`는 0), **행이 없으면 실행 중이 아니라는 뜻**이다. 읽기 쿼리와 같은 문장 하나에서 판정하므로 사이에 상태가 바뀌는 틈이 없다.
- `Store.NextSubscribers`는 실행 중이 아니면 `manager.ErrCampaignNotRunning`을 돌려주고, `pipe.NextSubscribers`는 파이프를 멈추기만 한다(완료 처리 안 함). 캠페인이 다시 실행 중이면 다음 스캔(기본 5초)이 이어 보낸다. 리스트가 없는 실행 중 캠페인은 전처럼 바로 완료된다.
- 바뀐 동작은 이것뿐이고 화면·API·설정·DB 구조는 그대로다.

### 정리: 쓰이지 않던 store 메서드

`cmd/manager_store.go`의 `DeleteSubscriber`는 쿼리가 요구하는 인자 둘 중 하나만 넘겨 항상 실패했고, `RecordBounce`는 맞지 않는 쿼리(`UpdateCampaignStatus`)를 불렀다. 둘 다 발송 엔진이 호출하지 않는 코드였고, 실제 반송 처리(`internal/core/bounces.go`의 `RecordBounce`, 반송 동작 「삭제」 포함)는 정상이다(`TestBounceActionDelete`). `DeleteSubscriber`는 인자를 채워 고쳤고 `RecordBounce`는 지웠다. upstream master(v7.0.0-beta.2)에도 같은 코드가 있어 따를 수정은 없다.

### upstream을 따라갈 때

`queries/campaigns.sql`의 `get-running-campaign`, `cmd/manager_store.go`(`NextSubscribers`, `DeleteSubscriber`, `RecordBounce` 삭제), `internal/manager/manager.go`(`ErrCampaignNotRunning`), `internal/manager/pipe.go`(`NextSubscribers`)에 `AXM (LST-25)` 주석이 붙어 있다.

### 운영 반영 때

DB 구조 변경이 없다. 이 이미지로 교체할 때 LST-20 절의 「운영에서 알 것」이 그대로 적용된다(이미 LST-20이 든 이미지에서 바꾸는 것이므로 겹쳐 뜬 동안의 중복 걱정은 없다).

## 증빙용 요약 복사 (LST-36)

캠페인 분석 화면(`/admin/campaigns/analytics`)에서 캠페인을 **하나만** 고르면 「증빙용 요약 복사」 버튼이 켜진다.
누르면 읽기 전용 글(블록 v1)을 모달로 보이고 클립보드로 복사한다. LAB-298 안 A 이고, AXIOM·SQL·DB는 바꾸지 않았다
(새 GET·쿼리 없음, 권한은 이 화면이 이미 쓰는 분석 API의 `campaigns:get_analytics` + 캠페인 리스트 권한 그대로).
단 하나의 Go 변경이 있다: 로그인 뒤 이동(`next`)이 쿼리 문자열을 버려서 확인 링크(`?id=&from=&to=`)가 로그인한 사람에게 캠페인을 보여 주지 못했다.
`internal/utils.SanitizeURI` 가 이제 정리한 경로 뒤에 원래의 쿼리 문자열을 그대로 붙인다(호스트는 여전히 버리고 경로는 이 사이트의 한 경로로 정리하므로 열린 리다이렉트는 아니다; `sanitize_uri_test.go`).
이 함수는 모든 로그인 이동에 쓰이므로 upstream 을 따라갈 때 같이 확인한다.

### 블록 v1

```
[listmonk 집계 v1]
기준 시각: 2026-11-19 15:30 KST
캠페인: #52 · 이름 (팀: 마케팅-2팀)
캠페인 UUID: <uuid>
발송 15,390 · 열람 1,664 (10.81%) · 클릭 27 (0.18%) · 반송 392 (2.55%)
정의: 발송=listmonk 발송 카운터(수신함 도착이 아님) · 열람/클릭=고유 수신자 수 · 반송=반송 기록 행 수 · 비율의 분모=발송
회신: 집계 전
포함 안 함: 이름·이메일 주소·본문·개인별 활동
확인 링크: <root_url>/admin/campaigns/analytics?id=52&from=<생성 unix초>&to=<기준 unix초> (listmonk 권한 필요)
```

- 글을 만드는 곳은 `frontend/src/proof-summary.js`(브라우저·Vue 의존 없음)이고 `frontend/tests/proof-summary.test.mjs` 가 줄마다 고정한다.
  같은 모듈의 `parseProofSummaryV1` 이 글을 값으로 되읽는다(AXIOM 붙여넣기 카드가 나중에 같은 문법을 쓰도록). 지금 화면은 쓰지 않는다.
  **형식을 바꾸려면 머리말을 v2 로 올리고 시험을 같이 바꾼다.** 블록은 화면 언어와 상관없이 한국어 고정이다.
- 숫자의 범위는 **캠페인 전체 기간**(캠페인 생성 시각 ~ 버튼을 누른 시각)이다. 화면에서 고른 날짜 범위와 차트는 건드리지 않는다.
  열람·클릭은 개별 추적이 켜져 있으면 고유 수신자 수다(분석 API 의 `get-campaign-analytics-unique-counts`). 캠페인 **목록**의
  열람·클릭은 이벤트 행 수라 같은 캠페인도 목록과 숫자가 다를 수 있다 — 그래서 정의 줄이 필수다.
- 확인 링크에 `from`/`to` 를 붙인 것은 링크를 열면 같은 범위로 열려 같은 숫자가 보이게 하려는 것이다(LAB-298 예시는 `?id=` 만 있었다).
- **「추적 없음」**(열람·클릭 줄을 숫자 대신 이렇게 쓴다; 반송은 늘 숫자): ① `privacy.disable_tracking` 이 켜져 있거나 ② `privacy.individual_tracking`
  이 꺼져 있거나(이때 API 는 고유 수가 아니라 이벤트 수를 낸다) ③ 발송이 있는데 캠페인 전체 열람·클릭 기록이 둘 다 0 일 때. ③ 은 태그 없이
  보낸 캠페인(NEWS-33)을 「0 = 무반응」으로 읽지 않게 하는 규칙이고, 아주 작은 캠페인의 진짜 0 반응도 「추적 없음」이 되는 한계가 있다.
  규칙은 `trackingStateFor` 한 곳에 있다.
- 버튼은 캠페인이 정확히 하나이고 상태가 `draft`/`scheduled` 가 아닐 때만 켜진다.
- 개인정보: 이름·이메일 주소·제목·본문·개인별 활동은 글에 없다(시험이 입력에 넣어 보아도 결과에 `@` 가 없음을 확인). 캠페인 이름은 넣는다 — 이름에 사람·브랜드명이 들어갈 수 있다.
- 팀은 캠페인 리스트의 `팀:` 태그다. 캠페인 객체의 `lists` 에는 태그가 없어 화면이 이미 받아 둔 리스트 목록(vuex `lists`)에서 찾고, 없는 리스트가 있으면 `queryLists` 를 한 번 더 부른다. 보관·삭제된 리스트만 있으면 `팀: 없음` 이 될 수 있다.

### 알려진 한계

- 삭제된 구독자의 열람·클릭은 `subscriber_id` 가 비어 `DISTINCT ON` 에서 하나로 합쳐져 고유 수가 조금 작을 수 있다.
- 개별 추적을 중간에 켰다 끈 캠페인은 고유 수와 이벤트 수가 섞인다. 열람은 이미지 차단·Apple Mail 개인정보 보호·스캐너로 틀리고, 발송은 접수 카운터다.
- 기준 시각은 숫자를 받은 시각이라 시간이 지나면 낡는다(모달이 제출 직전에 다시 복사하라고 안내한다).

### upstream을 따라갈 때

`frontend/src/views/CampaignAnalytics.vue` 에 포크 줄이 있다(검색 폼 아래 「proof-summary」 줄·모달, `onProofSummary`·`copyProof`·`proofDisabledReason`).
upstream 이 이 화면을 바꾸면 이 부분을 옮겨 붙인다. v7 에서 화면 구조가 바뀌면 다시 써야 한다(모듈과 시험은 그대로 쓴다).
`.github/workflows/axm-image.yml` 의 Cypress 목록에 `cypress/e2e/analytics-proof.cy.js` 가 들어 있다.

## 메일 본문의 숫자 표기 (LST-22)

**upstream 동작을 바꾼 변경이다.** 메일 템플릿이 추가 정보의 숫자를 찍는 표기만 바꿨다. 화면, API, 설정, DB(저장된 값·구조·마이그레이션)는 바뀌지 않았다.

### 고친 문제

추가 정보의 JSON 숫자는 Go에서 `float64`로 읽히고, Go 템플릿은 `float64`를 100만부터 지수로 찍는다. `{{ .Subscriber.Attribs.follower }}`가 `999999`까지는 그대로 나오지만 `1000000`은 `1e+06`, `1234567`은 `1.234567e+06`으로 나갔다. 표준 항목 `follower`를 JSON 숫자로 저장하고(LST-18) 개인화 메뉴에 ‘팔로워 수’가 항상 보이게 되면서 드러났다.

### 바뀐 동작

템플릿에 값을 넘기기 직전에 숫자를 `models.Number`(`models/axm_numbers.go`)로 바꿔 넘긴다. `float64`와 같은 종류의 값이고 찍히는 표기만 다르다.

- **표기**: `0.000001` 이상 `1e21` 미만은 자릿수 그대로 찍는다(`1234567`, `21474836480`, `1.5`, `0.00001`). 브라우저가 숫자를 보여 주는 규칙과 같아서 구독자 화면에 보이는 값과 같다. 그 밖(`1e21` 이상, `0.000001` 미만)은 전과 같은 지수 표기다.
- **대상 값**: 구독자 추가 정보(`.Subscriber.Attribs`), 캠페인 추가 정보(`.Campaign.Attribs`), 트랜잭션 메일의 데이터(`.Tx.Data`). 안쪽 객체와 배열의 숫자도 포함한다.
- **대상 경로**: 캠페인 발송, 테스트 발송, 관리 미리보기, 브라우저에서 보기, 공개 아카이브, 템플릿 미리보기, 트랜잭션 메일. 제목·본문·대체 본문·헤더에 모두 적용한다.
- **그대로인 것**: 비교(`gt .Subscriber.Attribs.follower 1000000.0`), `printf "%.0f"`, sprig의 `int`·`add`·`mul`·`div`·`default`·`toJson`은 전과 같은 결과를 낸다. 정수와 바로 비교하면(`gt .Subscriber.Attribs.follower 1000000`) 전처럼 오류이고, `gt (int .Subscriber.Attribs.follower) 1000000`으로 쓴다. 저장된 값, API 응답, postback 메신저가 보내는 JSON도 그대로다.
- **값의 형을 따지는 sprig 함수도 그대로다.** 템플릿에 적은 숫자(`3.0`)와 함수가 돌려준 숫자는 `float64`이고 추가 정보의 숫자는 `models.Number`라서, 형까지 같아야 같다고 보는 함수는 손대지 않으면 둘을 다른 값으로 본다. `has`·`mustHas`·`without`·`mustWithout`·`uniq`·`mustUniq`·`deepEqual`은 두 형을 같은 숫자로 보게, `typeOf`·`typeIs`·`typeIsLike`는 추가 정보의 숫자를 전처럼 `float64`라고 답하게, `round`는 셋째 값으로 추가 정보의 숫자를 받게 감쌌다(`internal/manager/numbers.go`의 `numberFuncs`). `{{ has 3.0 .Subscriber.Attribs.scores }}`, `{{ deepEqual .Subscriber.Attribs.follower 1234567.0 }}`, `{{ typeIs "float64" .Subscriber.Attribs.follower }}`는 전과 같이 `true`다.
- **함께 바뀌는 것**: 숫자를 글자로 바꾸는 `toString`·`toStrings`·`print`·`printf "%v"`·`cat`·`join`·`quote`·`squote`와 링크 주소·속성 안에 넣은 값도 자릿수로 나온다. 그 글자를 받아 쓰는 일도 새 표기를 따른다: `sortAlpha`의 순서, 숫자를 키로 준 `dict`의 키, 글자끼리의 비교. `printf "%T"`와 템플릿 오류 문구에 나오는 형 이름은 `float64` 대신 `models.Number`다. 계산 함수가 돌려준 소수(`addf`·`mulf`·`divf`·`round`·`float64`의 결과)는 추가 정보가 아니므로 전처럼 100만부터 지수로 찍힌다(`int`로 감싸거나 `printf "%.0f"`를 쓴다).

### 하지 않는 것

- 천 단위 쉼표를 넣지 않는다(`1,234,567`이 아니라 `1234567`). 저장된 숫자를 그대로 찍을 뿐이다.
- 9,007,199,254,740,992(2^53)를 넘는 정수는 `float64`의 한계로 전처럼 끝자리가 정확하지 않다.
- 문자열로 저장된 값(`"1,234,567"`, `"10K"`)은 적힌 그대로 나간다.
- 관리 미리보기는 예시 구독자(이름, 이메일, `city`)로 그리므로 `follower` 자리는 전처럼 비어 보인다. 실제 값은 테스트 발송으로 본다.
- 옵트인 확인 메일·알림 같은 시스템 메일 템플릿(`static/email-templates`)은 대상이 아니다. 기본 템플릿은 추가 정보를 쓰지 않는다.

### upstream을 따라갈 때

upstream 파일에 넣은 것은 다섯 곳의 호출 한 줄씩이고 모두 `AXM (LST-22)` 주석이 붙어 있다: `internal/manager/message.go`의 `NewCampaignMessage`, `models/campaigns.go`의 `CompileTemplate`, `models/messages.go`의 `TxMessage.Render`, `cmd/archive.go`의 `compileArchiveCampaigns`, `internal/manager/manager.go`의 `makeGnericFuncMap`(sprig 함수를 감싸는 `numberFuncs` 호출). upstream이 템플릿의 숫자 표기를 고치면 이 변경을 걷어 낸다.

sprig를 올릴 때는 `TestTemplateFuncsTakeNumberLikeFloat64`를 본다. 템플릿 함수를 모두 같은 인자로 두 번(추가 정보 값이 `float64`일 때와 `models.Number`일 때) 불러 결과를 견준다. 두 형을 다르게 다루는 함수가 새로 생기거나, 감싼 함수의 모양이 바뀌어 감싸지지 않으면 실패한다. 그때는 `numberFuncs`에 그 함수를 더한다.

### 검증

- Go 시험: `models/axm_numbers_test.go`(표기, 안쪽 값, 원본을 바꾸지 않음, JSON 출력 동일, 템플릿 비교·`printf`, 자기 자신을 담은 값), `internal/manager/numbers_test.go`(콘텐츠 형식 다섯 가지의 제목·본문·대체 본문·헤더, 템플릿 식 45가지, 템플릿 함수 전체를 `float64`와 `models.Number`로 불러 견주기), `cmd/axm_numbers_db_test.go`(Postgres에 저장된 값으로 실제 엔진이 보낸 메시지, 아카이브 제목·본문).
- 실제 이미지와 메일 수신기(Mailpit)로 돌린 결과는 LST-22 보고서에 있다.

## 표준 추가 정보 사전 (LST-18)

NEWS-40에서 정한 표준 추가 정보 항목 다섯 개와, LST-17에서 광고주 DB 시트에 맞춰 더한 네 개(`brand`, `website`, `mail_status`, `owner`)를 한 파일에 둔다: **`internal/core/axm_standard_attribs.json`**.
항목마다 이름(`key`), 값 형식(`kind`), 이 이름으로 모을 열 이름(`aliases`)이 있다. 서버는 이 파일을 바이너리에 넣고
`/api/config`의 `axm_standard_attribs`로 내려 준다. 가져오기 열 맞춤, 동적 리스트 조건, 구독자 목록의 조건, 캠페인 개인화 메뉴가
그 목록을 읽고, 구독자 목록의 열 묶음(`ColumnPresets`)은 이 사전의 이름만 쓴다. 고치는 화면과 DB 변경은 없다.

| 이름 | 라벨 | `kind` | 저장 형식 | 모으는 열 이름 |
|---|---|---|---|---|
| `country` | 국가 | `country` | ISO 3166-1 alpha-2, 대문자 두 글자 (`US`) | 국가, 지역, 나라, 국가코드, 국가 코드, 거주 국가, country, country code, region, nation |
| `follower` | 팔로워 수 | `integer` | 0 이상 정수, JSON 숫자 (`14900`) | 팔로워, 팔로워 수, 팔로어, 팔로어 수, follower, followers, follower count, followers count |
| `company` | 회사 | `text` | 적힌 그대로 | 회사, 회사명, 기업명, 소속, 업체명, 상호, 법인명, company, company name, organization |
| `title` | 직함 | `text` | 적힌 그대로 | 직함, 직책, 직급, 직위, title, job title, job rank, position |
| `industry` | 업종 | `text` | 적힌 그대로 | 업종, 산업, 산업군, 카테고리, 분류, 대분류, industry, sector, category |
| `brand` | 브랜드 | `text` | 적힌 그대로 | 브랜드, 브랜드명, 브랜드 이름, 회사명(브랜드명), brand, brand name |
| `website` | 홈페이지 | `text` | 적힌 그대로 | 홈페이지, 웹사이트, 웹 사이트, 회사홈페이지, 회사 홈페이지, 브랜드 홈페이지, website, homepage, web site |
| `mail_status` | 메일 발송 상태 | `text` | 적힌 그대로 | 메일 발송여부, 메일발송여부, 메일 발송, 메일발송, 발송여부, 발송 여부, 발송 상태, 회신, 회신여부, 회신 여부, 회신 상태, mail status, outreach status, reply |
| `owner` | 담당자(우리 쪽) | `text` | 적힌 그대로 | 담당, 담당자, 담당자명, 담당자 이름, 영업 담당, 영업담당, 내부 담당, owner, account owner, sales owner |

LST-17에서 더한 네 항목과 `industry`의 새 이름은 공유 드라이브의 광고주 DB 시트 5개의 열 머리에서 잡았다(값은 옮기지 않았다). 알아둘 점: 카테고리·분류·대분류는 새 항목이 아니라 `industry`로 모은다. 「담당자」는 우리 쪽 담당(`owner`)으로 제안하지만 시트에 따라 광고주 쪽 연락 담당일 수 있어 열 맞춤 화면에서 사람이 이름 칸으로 바꾼다. 「성함」·「이메일」은 구독자의 이름·이메일 칸이고 가져오기 이메일 열에 「대표이메일」이 더해졌다. `csv-import.test.mjs`가 시트 5개의 머리글이 어디로 가는지 매번 확인한다. 한 파일에 같은 뜻의 열이 둘이면 첫 열만 표준 이름을 받는다(다이소의 분류·회신 등). LST-18 시험이 「브랜드명」·「카테고리」는 표준으로 모으지 않는다고 못 박아 두었던 것은 이 변경으로 지웠다.

열 이름은 대소문자·공백·밑줄·하이픈을 무시하고 비교한다(`Follower Count` = `follower_count`). 한 이름이 두 항목을 가리키면
서버가 기동하지 않는다(시험이 확인한다). 항목을 더하거나 열 이름을 더할 때는 그 JSON 파일과 i18n의 `subscribers.standard.<이름>`을
고치고 이미지를 다시 빌드한다. 새 `kind`는 Go(`parseStandardAttribs`)와 프론트(`frontend/src/lib/standard-attribs.js`의 `convertValue`)에도 넣는다.
프론트 단위 시험은 같은 JSON 파일을 읽으므로 사전을 따로 베껴 둘 곳이 없다.

가져오기 열 맞춤(브라우저 Worker)이 하는 일:

- **이름 제안**: 열 이름이 위 열 이름이면 표준 이름을 키로 제안한다. 한 파일에 같은 뜻의 열이 둘이면 첫 열만 받는다.
  이 열은 기본으로 「가져오지 않음」이다(LST-92, 아래 「CSV 열 맞춤」). 제안한 키는 남겨 두어 사람이 열을 「추가 정보」로 켜는 순간 채워지고,
  「표준 항목으로 인식된 열 N개 켜기」 버튼이 한 번에 켠다.
  이 화면이 예전에 지어서 브라우저에 기억해 둔 이름(`region`, `palrowo`, `company_name`, `job_title`, `job_rank`)은 표준 이름으로 바꾸고,
  사람이 고른 다른 이름은 그대로 기억한다. 표준과 비슷한 이름(`followers`, `region`)을 직접 적으면 알려 주고 한 번에 바꿀 수 있게 한다(막지 않는다).
- **값 변환**: `country`로 저장하는 열은 두 글자 코드(대소문자 무관), ISO 국가 249개의 영문·한글 이름(CLDR 48),
  흔한 약칭·현지 이름(`USA`, `UK`, `UAE`, `Polska`, `대한민국`)을 코드로 바꾼다. 표는 `frontend/src/lib/countries.js`다.
  도시·주·두 나라·`EU`·국내 시·도는 국가로 읽지 않는다. `follower`로 저장하는 열은 쉼표(`14,900`), `K`·`M`·`B`(`10K`, `1.2M`),
  억·만·천·백(`1만`, `3.5천`, `1만 2천`, `2천만`), 끝의 `명`을 읽어 정수로 바꾸고 attributes JSON의 숫자로 보낸다.
  단위가 붙은 소수는 반올림한다(`1.2345K` → 1235). 단위 없는 소수(`12.500`, `14900.5`)는 다른 나라의 천 단위 표기일 수 있어
  숫자로 읽지 않는다(`14900.0`은 읽는다). `약 1만`, `10K+`, 음수, 자릿수가 맞지 않는 쉼표도 읽지 않는다.
- **값이 없다는 표시**: 두 항목에서 `-`, `N/A`, `Unknown`, `없음`, `모름`, `미상` 같은 칸은 빈 칸으로 보고 항목을 저장하지 않는다.
- **읽지 못한 값**: 그 줄이 ‘확인 필요’가 되고 업로드할 수 없다. 줄에서 ‘이 값들은 비우고 가져오기’(그 구독자는 그 항목 없이 저장)나
  ‘다른 항목 이름 쓰기’(표준이 아닌 이름으로 적힌 그대로 저장)를 고른다. 읽지 못한 값을 표준 항목에 그대로 넣는 경로는 없다.
  건수와 예시는 그 줄, 검사 결과의 ‘표준 항목 값 변환’(원본 행 번호 포함), 미리보기(처음 5행과, 그 안에 없으면 읽지 못한 값이 있는 행 3개까지)에 보인다.
- `company`·`title`·`industry`·`brand`·`website`·`mail_status`·`owner`와 표준이 아닌 이름, ‘태그’로 저장하는 열은 지금처럼 trim만 한다.

조건을 거는 두 화면(동적 리스트, 구독자 목록)은 항목 목록 맨 위에 표준 항목을 항상 보여 주고(최근 구독자 표본에 없어도),
`country` ‘같음’ 조건의 값이 코드가 아니면 코드를 알려 준다(`미국` → “‘US’로 바꾸기”). 개인화 메뉴는 표준 항목을 라벨과 함께 항상 보여 준다.

적용 범위 밖:

- ‘원본 그대로 올리기’, 구독자 API, 구독자 편집 창은 이름·값을 바꾸지 않는다. 서버는 형식을 강제하지 않는다.
- 이미 저장된 값은 바꾸지 않는다. 운영 DB의 `region` → `country` 변환은 별도 작업(NEWS-40의 변환 초안)이다.
  그 초안은 `country`를 가진 구독자가 이미 있으면 멈추므로, **변환을 먼저 하고 이 기능이 든 이미지를 배포한다.**
- 숫자로 저장한 `follower`가 메일 본문에서 100만부터 `1.234567e+06`으로 찍히던 문제는 LST-22에서 고쳤다(위 ‘메일 본문의 숫자 표기’).
  메일에는 저장된 숫자가 자릿수 그대로 찍힌다(`1234567`). 조건·정렬·목록 표시는 숫자로 맞게 읽는다.

Go 변경은 사전 파일과 읽는 코드, `/api/config` 필드 하나다. SQL·schema·마이그레이션·기존 API 계약 변경은 없다.

## CSV 열 맞춤

구독자 → 가져오기에서 CSV를 선택하면 브라우저 Worker가 UTF-8(BOM 포함) 또는 CP949를 엄격히 읽는다.
파일의 열 하나를 한 줄로 보여 주는 목록(열 이름·예시 값 최대 3개 | 저장할 곳 | 상태)에서
이메일·이름·추가 정보(문자열)·태그(쉼표로 나눈 여러 값)·가져오지 않음을 지정한다(LST-11).
맨 위 요약은 가져옴·가져오지 않음·확인 필요 열의 수를 보여 주고, 확인 필요를 누르면 첫 문제 줄로 이동한다.
이메일은 하나, 이름은 최대 하나이며 항목 이름(키)은 중복될 수 없다. 신규 키는 영문 snake_case이고,
선택한 리스트 최대 5개에서 최근 50명씩 찾은 기존 키와 브라우저에 기억된 키도 선택할 수 있다.
키 샘플에는 누락이 있을 수 있으며 조회 권한이 없으면 직접 입력으로 진행할 수 있다.

**기본은 이메일 열만 가져온다(LST-92).** 파일을 올린 직후 이메일 열을 뺀 모든 열(이름·표준 항목·태그로 인식된 열 포함)은 「가져오지 않음」이고,
사람이 줄의 「저장할 곳」을 골라 켠다. 가져오지 않는 열도 아래 규칙으로 만든 키와 「힌트」(이름 열은 이름, 태그 열은 태그, 표준 사전의 열은 추가 정보)를
들고 있어서, 켜는 즉시 키가 채워져 있다(기억에서 켜진 채 올라온 열도 힌트를 가져서, 되돌린 뒤에도 다시 켤 수 있다). 표준 항목 열의 상태에는 「가져오지 않음 · 표준 항목(국가)으로 인식」이라고 적는다.
목록 위의 일괄 버튼은 둘이다: 「표준 항목으로 인식된 열 N개 켜기」(힌트가 있는 열을 그 역할로 켠다. 이름 열은 하나만, 이미 이름 열이 있으면 켜지 않는다.
인식된 열이 없으면 숨김)와 「모두 가져오지 않음으로 되돌리기」(이메일 열만 남긴다. 키·힌트는 남는다. 항상 보인다. 「켜기」를 누르면 포커스가 이 버튼으로 옮겨 간다).
이메일만 가져오는 상태(켠 열 0개)가 정상이며 경고가 아니다. 단 「사용자 정보 덮어쓰기」가 켜져 있으면 기존 구독자의 이름이 이메일로 만든 이름으로 바뀌고 추가 정보가 모두 지워지므로
열 목록 아래에 빨간 경고(`map-overwrite-strong`)를 보이고, 켠 열이 하나라도 있으면 기존 노란 경고로 돌아간다.
원본 그대로(raw) 업로드에는 이 기본값이 적용되지 않는다(모든 열이 서버 규칙대로 들어간다).

키는 열 이름에서 자동으로 만든다. 순서는 ① 이 브라우저가 기억한 지정 ② 표준 추가 정보 사전의 이름(지역 → `country`,
아래 ‘표준 추가 정보 사전’) ③ 이미 쓰는 키 가운데 열 이름과 대소문자·공백·밑줄·하이픈만 다른 것(TikTokerURL → `tiktokerurl`)
④ `csv-import.js`의 한글 사전(고객등급 → `customer_grade`) ⑤ 음절 단위 로마자 표기(가입 경로 → `gaip_gyeongro`,
화면에 자동으로 만든 이름이라고 표시)다. 이름을 만들 수 없는 열은 `column_N`을 쓴다.
규칙에 어긋나는 입력은 같은 방식으로 만든 대체 이름을 그 줄의 버튼으로 제안한다. 한글 이름을 새 키로 저장하지는 않는다.

일반 값은 trim한 문자열로 유지하고 태그만 쉼표로 나눠 빈 값·중복을 제거한 배열로 저장한다.
표준 항목 `country`·`follower`로 저장하는 열만 값을 정해진 형식으로 바꾼다(아래 ‘표준 추가 정보 사전’).
빈 속성 셀은 키를 생략한다. 이메일을 정리한 뒤 빈 값·형식 오류·CSV 오류를 제외하고,
파일 안 중복은 첫 행만 남긴다. 따옴표 오류는 뒤쪽 행의 경계와 개수를 확신할 수 없어 파일 전체를 거절한다.
예시 값·검사 결과·미리보기는 가리지 않고 파일의 값을 그대로 보여 준다(LST-11에서 가림을 없앴다).
값은 업로드 전까지 브라우저를 벗어나지 않으며, 브라우저에 기억하는 것은 열 이름·저장할 곳·키뿐이다.
브라우저 검사가 서버의 최종 이메일·권한·도메인 검증을 대신하지는 않는다.
검사 결과를 확인해 업로드하면 email,name,attributes UTF-8 CSV로 재구성하여 기존 import API로 보낸다.
열 맞춤에는 원본 10 MiB·데이터 50,000행·결과 20 MiB 상한이 있다.

표준 헤더와 UTF-8인 CSV는 원본 업로드가 기본이며 기존 중첩 attributes JSON을 보존한다.
원본 업로드에는 열 맞춤 상한을 적용하지 않는다. 10 MiB를 넘으면 Worker가 512 KiB씩 읽어
전체 UTF-8 유효성을 검사하고 헤더 일부만 보관하며, 파일 전체를 변환용 메모리에 복사하지 않는다.
CP949는 열 맞춤을 거쳐야 한다. ZIP 내부 열 맞춤·XLSX·속성 부분 병합은 지원하지 않는다.
사용자 정보 덮어쓰기는 기존 속성 전체를 대체하며 두 덮어쓰기 옵션은 기본 off다.
같은 화면에서 시작한 열 맞춤 작업은 보낸 행 수와 서버 imported 수가 다르면 완료 상태여도 경고한다.
새로 고친 화면에서는 이전 작업에 보낸 행 수를 알 수 없다. 최종 결과는 서버 로그와 함께 대조한다.

맞춤은 업로드 시작 시 localStorage의 listmonk.axm.importMapping.v2에 열 이름·지정·키만 최대 200개 기억한다.
**사람이 직접 바꾼(켜거나 끄거나 키를 고친) 열만 기억한다**(LST-92). 제안만 받은 열은 기억하지 않아서 다음 파일에서도 기본값(가져오지 않음)이 그대로다.
v1은 건드리지 않은 열까지 `attribute`로 기억했으므로 v2로 키를 바꿔 읽지 않는다(옛 기본값이 되살아나지 않는다. 잃는 것은 기억한 키 이름뿐이고 표준 사전이 대부분 다시 제안한다).
구독자 값은 저장하지 않으며 저장소 사용이 불가능해도 동작한다.
Go·SQL·schema·기존 API 계약 변경과 DB 마이그레이션은 없다.
영어·한국어 문구를 제공하며 다른 언어는 기존 영어 fallback을 사용한다.

Dockerfile.axm은 Node 순수 모듈 시험을 실행한다. axm-image는 packed 이미지의 실제 Worker를 사용하는
Chromium Cypress 시험도 거친 뒤 태그 조건을 만족할 때만 게시한다.
CP949 확장 한글(똠, 8C 63)은 브라우저에서 검증하며 Node TextDecoder 결과를 대신 사용하지 않는다.

## 테스트 메시지를 구독자가 아닌 주소로 (LST-41)

업스트림의 캠페인 「테스트 메시지 발송」은 DB에 있는 구독자에게만 간다. 그래서 담당자가 회사 주소를 리스트에 넣어 두었고 그 주소가 본 발송에 섞였다. 이 포크는 아래 주소로도 테스트 메시지를 보낸다. 그 주소를 구독자로 만들지 않는다.

받는 주소는 서버가 하나씩 판정한다(`cmd/axm_test_send.go`의 `classifyTestRecipients`).

| 순서 | 조건 | 결과 |
|---|---|---|
| 1 | 구독자이고 보내는 사람이 그 구독자를 볼 수 있음 | 그 구독자 값으로 보낸다 |
| 2 | 로그인한 사용자 본인 주소. 메일함에서 확인된 주소만 해당한다(아래) | 견본으로 보낸다 |
| 3 | 주소의 도메인이 설정 `axm.test_domains`에 있음 (정확히 같은 도메인, 서브도메인 제외) | 견본으로 보낸다 |
| 4 | 그 밖 | 거부 |

- **본인 주소**는 프로필 이메일만으로는 인정하지 않는다. 비밀번호 계정은 프로필 이메일을 아무 주소로나 바꿀 수 있고, SSO 제공자가 넘겨 준 이메일도 확인된 것인지 서버가 알 수 없기 때문이다. 그 메일함이 한 번 확인해야 한다. 확인되지 않은 본인 주소로 테스트를 보내면 요청은 400(`data.own_unverified`)으로 거부되고, 서버가 그 주소로 확인 메일을 보낸다(같은 주소로는 1분에 한 통. 프로필 이메일을 바꿨으면 새 주소로 바로 보낸다. 확인 메일도 10분 30통 한도에 들어간다). 프로필 이메일이 허용 도메인 주소면 확인 없이 받고, 그때도 본인 주소로 쳐서 기본 견본의 이름은 계정 이름이다. 메일의 링크(`/test-address/verify/<토큰>`, 24시간·1회용)를 열어 확인 버튼을 누르면 그 뒤로는 본인 주소로 받는다. 링크를 여는 것만으로는 확인되지 않는다. 기록은 `axm_test_addresses`에 사용자당 한 행으로 둔다. 프로필 이메일을 바꾸면 새 주소는 다시 확인해야 하고, 한 사용자의 확인은 다른 사용자에게 통하지 않는다. 계정 종류(비밀번호·SSO)와 발신 도메인 설정을 가리지 않고 새 설치 기본값에서도 동작한다. API 사용자는 해당 없다.
- **거부가 하나라도 있으면 아무에게도 보내지 않는다.** 400 응답의 `data.rejected`에 그 주소들이 담기고 화면이 빨갛게 표시한다. 업스트림은 그런 주소를 말없이 빼고 나머지에게만 보냈다. 볼 수 없는 리스트에만 있는 구독자도 같은 거부로만 답하므로 구독자인지는 드러나지 않는다.
- **견본**은 ID가 없고 UUID가 dummy(`00000000-…`)인 구독자다. 견본에게 가는 메일은 미리보기처럼 **캠페인 UUID도 dummy**로 렌더한다. 값은 요청의 `sample`로 정한다. 없으면 기본 견본(이름은 본인 주소면 계정 이름, 그 밖에는 주소의 @ 앞부분. 추가 정보는 미리보기 견본과 같음), `{"subscriber_id": N}`이면 그 구독자의 이름·추가 정보를 빌리고(구독자 조회 권한과 그 구독자를 볼 권한이 필요), `{"name": …, "attribs": {…}}`이면 적은 값을 그대로 쓴다(이름 200자, 추가 정보 8KB JSON 객체까지). 직접 적은 견본은 비운 값도 빈 채로 나가고 미리보기도 같다.
- 기본 견본일 때 구독자는 본인 값으로 받는다. 구독자 값이나 직접 입력을 고르면 **모든 수신자**가 그 견본으로 받는다.
- 미리보기(`POST /api/campaigns/:id/preview`)도 폼 값 `sample`(같은 JSON)을 받아 같은 규칙으로 렌더한다.
- **한도**는 코드 상수다. 요청당 10명, 사용자당 10분에 30통(구독자에게 가는 것도 센다). 넘으면 429와 `Retry-After`를 준다. 렌더 오류 등으로 나가지 못한 통수는 그 요청이 잡아 둔 몫에서만 돌려준다. 세는 곳은 메모리라서 재시작하면 지난 기록을 잊고, 인스턴스가 둘 이상이면 인스턴스마다 따로 센다.
- **감사 기록** `campaign.test`를 요청마다 한 행 남긴다. 건수는 보낸 통수, 상세는 종류별 통수(`subscribers`·`own`·`internal`), 구독자가 아닌 수신 주소의 도메인(`domains`), 견본 종류(`sample`)와 값을 빌린 구독자 ID다. 주소와 견본 값은 남기지 않는다. 로그인 ID가 이메일인 계정(SSO가 만든 계정)은 그 주소가 곧 수신 주소일 수 있어, 이 행에서는 사용자 이름 칸의 주소도 `[email]`로 가린다(누구인지는 `user_id`로 안다). 한도에 걸린 시도는 서버 로그에만 남는다.
- 설정 `axm.test_domains`는 설정 → 일반의 「테스트 메시지 발송」 구역에서 바꾼다. 마이그레이션 `v6.2.1-axm.14`가 키를 만들면서 그때의 `axm.sender_domains` 값을 복사한다. 이미 키가 있으면 건드리지 않는다. 새로 설치하면 빈 목록이다. 비어 있으면 구독자와 확인된 본인 주소만 받는다. 같은 마이그레이션이 테이블 `axm_test_addresses`와 인덱스 하나를 만든다(**새 테이블 1개**, 시퀀스 없음). 운영 백업 역할은 기본 권한으로 읽지만, 교체 뒤 「못 읽는 테이블·시퀀스 0개」를 확인하고 백업을 1회 돌린다.

**업스트림과 달라진 추적 동작.** 견본 메일의 링크·픽셀·수신거부 주소는 캠페인 UUID와 구독자 UUID가 모두 dummy다. 구독자 UUID만으로는 견본을 가릴 수 없다. 개별 추적(`privacy.individual_tracking`)이 꺼져 있으면 실제 캠페인 메일도 구독자 자리에 같은 dummy UUID를 쓰기 때문이다.

- `LinkRedirect`(`cmd/public.go`): 캠페인 UUID가 dummy면 주소만 찾아 리디렉트하고 기록하지 않는다. 업스트림은 미리보기 화면의 링크를 눌러도 캠페인 없는 클릭 행을 넣었다.
- 열람 픽셀은 업스트림이 이미 dummy 캠페인을 기록하지 않는다. 바꾸지 않았다.
- 실제 캠페인 메일과, 구독자가 본인 값으로 받은 테스트 메시지의 열람·클릭은 개별 추적을 켜든 끄든 업스트림과 같이 캠페인 통계에 들어간다.

견본 메일의 수신거부 링크는 dummy 구독자를 찾지 못해 오류 안내 페이지를 보여 주며 구독 상태를 바꾸지 않는다. 「브라우저에서 보기」 링크는 `/test-message/<토큰>`으로 바꿔 넣고(`sampleBrowserLink`), 보낸 메일 본문을 그 토큰으로 서버 메모리에 둔다. 페이지는 보낸 메일을 그대로 보여 준다(고른 견본 값, 저장 전 본문 포함). 견본 구독자는 DB에 없고 시험 본문은 저장 전일 수 있어 나중에 다시 렌더할 수 없기 때문이다. 24시간, 최근 200통·합계 64MiB까지 두며(넘으면 오래된 것부터 버린다) 서버를 다시 시작하면 사라진다. 그 뒤에는 캠페인 보기와 같은 「이메일 메시지를 찾을 수 없습니다」 안내(404)가 나온다. 한 통이 64MiB를 넘으면 두지 않고 링크도 바꾸지 않는다. 링크가 HTML 본문에 없고 텍스트 대체 본문에만 있어도 바꾼다. 인스턴스가 둘 이상이면 보낸 인스턴스에서만 열린다. 이 페이지는 관리자 화면과 같은 출처에서 작성자의 HTML을 그대로 내보내므로 `Content-Security-Policy: sandbox …`로 격리한다(스크립트·폼 없음, 세션에 접근 못 함). 라우트는 캠페인 보기와 같이 크롤러 차단 그룹에 둔다.

운영 반영은 별도 승인으로 진행한다. 이미지 교체 뒤 `SELECT value FROM settings WHERE key = 'axm.test_domains'`가 의도한 도메인인지 확인한다. 이전 이미지로 되돌리면 설정 키와 테이블은 DB에 남고 이전 이미지는 이를 읽지 않는다. 그 상태에서 이전 이미지의 설정 화면으로 전체 저장을 해도 키는 지워지지 않는다.

## 최근 N일 발송자 제외 — 미리보기·저장 (LST-34)

캠페인 설정의 리스트 선택 아래에서 규칙을 켜면 대상·제외·예상 발송 수와 계산 기준 시각을 보여 준다.
규칙은 기본 꺼짐이다. 켜면 최근 14일·전사에서 시작하며 기간은 7·14·30일 중에서 고른다.
캠페인을 저장할 때 규칙을 함께 저장한다. 복제한 캠페인은 복제 창의 선택을 따른다(LST-65: 원본에 규칙이 있으면 이어받기가 기본).

- **대상**은 지금 고른 리스트의 발송 가능 인원이다. 일반·동적 리스트가 겹쳐도 구독자당 한 번 센다. 차단 주소, 해지 상태, 더블 옵트인 미확인 주소는 각 리스트의 기존 발송 자격 기준을 따른다.
- **제외**는 기준 시각부터 최근 N일 안에 다른 일반 캠페인의 메일 서비스를 통해 접수된 대상이다. `axm_campaign_sends`에서 구독자당 한 번 세며 시험 발송, 옵트인 캠페인, 편집 중인 캠페인의 기록은 집계에서 빠진다. 접수 후 반송된 주소도 포함한다.
- **전사**는 모든 팀의 일반 캠페인, **같은 팀**은 지금 선택한 리스트의 `팀:` 태그와 겹치는 리스트로 보낸 일반 캠페인, **고른 캠페인**은 조회 권한이 있는 명시적 이전 캠페인 최대 20개를 센다. 같은 팀 범위는 팀 태그가 필요하며 태그 수정이나 리스트 삭제에 따라 값이 달라진다.
- 고른 캠페인이 삭제되면 남은 캠페인으로 규칙을 불러오고 미리보기를 계산한다. 전부 삭제되면 저장된 규칙은 꺼짐으로 표시한다. 기간 등을 다시 저장하면 남은 캠페인 ID만 저장된다.
- 기록 시작 시각이 조회 기간보다 늦으면 화면에 알려 준다. 발송 기록은 12개월만 보존되며(끝나지 않은 캠페인이 이어 보내는 데 필요한 체크포인트 위 기록은 예외로 남는다, LST-72) 캠페인을 삭제하면 관련 행도 삭제된다. 기록 누락과 삭제분은 미리보기에서 확인할 수 없다.
- **규칙을 켜 두면 발송 때 실제로 뺀다**(LST-65, 아래 새 절). 이 절의 숫자(대상·제외·예상 발송)는 같은 규칙으로 센 미리보기이며, 발송 전 확인 창(LST-48)의 인원과 같은 기준이다. 결과를 리스트로 굳히는 「뺀 결과를 리스트로 따로 저장 (선택)」(LST-46)은 그대로 있다. 미리보기와 규칙 저장은 캠페인 관리 권한, 규칙 조회는 캠페인 조회 권한을 따른다. **첫 발송이 시작되기 전의 초안·예약 상태에서 규칙을 바꿀 수 있다.** 일시정지 후 재개를 예약한 캠페인도 규칙은 잠긴다. 저장과 해제는 `campaign.recent_rule` 감사 기록에 남고, 저장하면 캠페인의 `updated_at`이 올라 열려 있던 발송 확인 창은 409로 다시 읽는다.

마이그레이션 `v6.2.1-axm.13`은 규칙 테이블 `axm_campaign_recent_rules` 하나와 SQL 함수 두 개를 추가한다.
꺼진 규칙은 행을 두지 않으며 캠페인 삭제 시 함께 삭제된다. 새 시퀀스는 없다. 운영 반영은 별도 승인으로 진행하며 이미지 교체 뒤 백업 역할이 새 테이블을 읽는지 확인하고 백업을 실행한다.
이전 이미지로 되돌리면 규칙 테이블은 DB에 남고 이전 이미지는 이를 읽지 않는다.

PostgreSQL 17.7 로컬 컨테이너에서 합성 구독자 40만 명을 한 리스트에 두고, 일반 캠페인 50개의 접수 이력 120만 행으로 집계 SQL을 측정했다. 단위는 초이며 팀 두 개와 고른 이전 캠페인 세 개를 사용했다.

| 제외 범위 | 7일 | 14일 | 30일 |
|---|---:|---:|---:|
| 전사 | 2.14 | 1.81 | 2.12 |
| 같은 팀 | 1.50 | 1.74 | 1.66 |
| 고른 캠페인 | 1.01 | 1.72 | 1.89 |

같은 구독자 수에 일반 캠페인 300개의 접수 이력 1,500만 행을 넣어 다시 측정했다.

| 제외 범위 | 7일 | 14일 | 30일 |
|---|---:|---:|---:|
| 전사 | 7.67 | 8.76 | 7.44 |
| 같은 팀 | 4.37 | 3.87 | 5.21 |
| 고른 캠페인 | 3.52 | 3.88 | 3.67 |

기록 시작 시각의 `MIN(sent_at)` 조회는 별도로 각각 0.03초와 0.31초였다.
두 크기의 `EXPLAIN (ANALYZE, BUFFERS)`에서 `idx_axm_sends_sub`가 구독자 ID와 발송 시각을 인덱스 조건으로 사용했다. 두 측정 모두 집계 1초 목표를 넘겼다.

업스트림 v7로 옮길 때 SQL·Go의 미리보기와 저장 로직은 별도 파일에 있다. 새 관리 화면에서 이 API를 호출하도록 다시 연결한다.

## 발송 전 확인 창 (LST-48)

시작·재개·예약은 모두 한 창을 거친다. 이전의 「정말로 진행하시겠습니까?」 한 줄을 대신하며, 입구 네 곳(캠페인 화면의 「시작」·「예약」, 목록의 시작·재개 로켓·예약 시계 아이콘)이 같은 컴포넌트(`frontend/src/components/CampaignSendConfirm.vue`)를 연다. 일시정지·취소·예약 해제·삭제의 확인은 그대로다. 마이그레이션·새 테이블·새 설정은 없다.

**창에 보이는 것**: 제목과 버튼에 받는 인원(「N명에게 지금 보냅니다」「N명에게 보내기」), 캠페인 이름, **받는 사람이 실제로 보게 될** 메일 제목·보내는 사람·답장 주소, 받는 리스트와 리스트별 인원 및 합계(둘 이상의 리스트에 있어 한 번만 센 사람 수, 이미 뺀 차단·수신거부·미확인 수), 지금 보내는지·예약 시각(캠페인 화면에서 고른 시간대의 이름과 UTC 오프셋, 한국이 아니면 한국 시각 병기, 남은 시간 — 아래 「시간대」)·재개 진행(보낸 수/전체·일시정지 시각과 「남은 약 N명」), 「보내기 전 점검」 줄들, 인원을 센 시각. 불러오는 중·실패 상태에도 캠페인 이름(실패는 제목도)이 보인다. 경고가 있으면 버튼이 「그대로 N명에게 보내기」가 된다.

**서버**: `GET /api/campaigns/:id/preflight`(캠페인 조회 권한, `cmd/axm_preflight.go`, 읽기만 한다). 초안·일시정지·예약(LST-67) 캠페인을 받는다(그 밖은 400). 캠페인은 발송처럼 읽는다(LST-44의 `axm-campaign-for-send-check`: 템플릿이 없으면 기본 템플릿, 첨부, 리스트 없음). 수신거부·제목 렌더링도 발송처럼 인라인 이미지와 첨부를 채운 뒤 한다.
- `mode`는 상태 변경이 **실제로 할 일**이다. 일시정지면 `resume`, 이미 예약된 캠페인(LST-67)이면 `scheduled`, 예약 시각이 있는 초안이면 `schedule`(상태 쿼리가 `running` 요청도 예약 시각이 있으면 `scheduled`로 바꾼다), 아니면 `start`.
- `subject`·`from_email`·`reply_to`는 **받는 사람이 실제로 보게 될 값**이다(`sendEnvelope`). 발신자 정책이 켜져 있고 초안이면 시작하는 사람 기준(`resolveFrom`), 아니면 저장된 값이고, 이메일 캠페인은 SMTP 서버 설정의 이메일 헤더(`email_headers`)와 캠페인의 사용자 정의 헤더가 `From`·`Subject`·`Reply-To` 필드를 덮어쓴 채 나가므로(`internal/messenger/email`: 서버 헤더가 먼저, 캠페인 헤더가 그 위에, 여러 헤더 묶음 중에는 처음 것) 그 값을 보인다. 보낼 수 있는 SMTP 서버(보내는 주소로 고른 풀, 없으면 전체)가 그 헤더를 서로 다르게 설정하면 값이 서버에 달려 있으므로 `mail.headers` 경고를 낸다(`Emailer.ServerHeaders`). 답장 주소는 발신자 정책이 켜진 때만 캠페인의 값을 쓴다(정책이 켜지면 헤더보다 앞선다). 이메일이 아닌 메신저는 헤더를 쓰지 않는다. 제목 필드와 캠페인 사용자 정의 헤더 값에 템플릿 식이 있으면(`발송 확인 {{ .Campaign.Name }}`, `{{ .Campaign.UUID }}` 등) 발송기처럼 렌더링한 결과를 보인다(`Manager.RenderedEnvelope`: 캠페인의 실제 UUID, 발송기가 처음 읽는 상태, 실제 발신 주소, 상태 변경이 정하는 `updated_at`(지금), 예시 구독자 기준). 제목과 헤더는 본문과 따로 렌더링한다 — 예시 구독자로 본문을 채울 수 없어도(구독자 속성 배열 등) 구독자와 무관한 제목은 보인다. 제목 아래 안내(`subject_note`): `rendered`(렌더링한 결과), `unrendered`(예시 구독자로 채울 수 없어 쓰인 그대로), `varies`(템플릿이 `Date` 함수를 부르거나, 발송기가 읽을 수 있는 다른 상태나, 시각의 모든 자리(날·12/24시·분·초)가 바뀌도록 옮긴 `updated_at`·`started_at`으로 렌더링하면 제목·보내는 사람·답장 주소·참조가 달라짐 — 보내는 진행 수가 `updated_at`을 바꾸고 재시작하면 다시 읽으므로 메일마다 다를 수 있다). 발송기도 헤더 값을 메일마다 렌더링한다(`CampaignMessage.render`). 헤더는 렌더링된 제목·본문을 `{{ .Subject }}`·`{{ .Body }}`로 읽는다. 창도 발송과 같이 삽입 이미지·첨부를 채우고 제목 → 본문 → 헤더 순으로 렌더링하며, 본문을 그 구독자로 렌더링할 수 없을 때만 제목과 헤더를 따로 렌더링한다. `Subject` 헤더가 있으면 그 값이 이긴다. SMTP 서버 설정의 헤더(`email_headers`)는 렌더링되지 않으므로 쓰인 그대로다.
- **참조 주소**(`copies`): `Cc`·`Bcc` 헤더(캠페인의 첫 묶음, 없으면 SMTP 서버 설정)의 주소는 메일마다 함께 받는다(`internal/messenger/email`이 쉼표로 나눠 봉투에 넣는다). 창의 인원(「N명에게」)은 구독자 수이므로, `mail.copies` 경고 줄 하나에 그 주소와 「인원보다 M통이 더 갑니다」(M = 인원 × 주소 수)를 적는다(승인 시안대로 받는 사람 영역에는 따로 상자를 두지 않는다). `Cc`·`Bcc`·`From`·`Reply-To` 헤더는 **헤더마다 따로** 구독자 정보에서 값을 가져오는지 본다(헤더 템플릿이 메일마다 다른 값 — `.Subscriber`, 사람마다 렌더링되는 `.Body`·`.AltBody`, 제목 템플릿이 사람마다 다를 때의 `.Subject`(제목은 발송기가 컴파일하는 대로 축약 표기 `{{ MessageURL }}` 등을 `{{ MessageURL . }}`로 펼쳐 읽는다. `with`·`range` 안의 `.`은 그 값이라 `{{ with .Campaign.Attribs.edition }}{{ . }}{{ end }}`는 모두에게 같다. 이름 있는 템플릿은 렌더링되는 대로 따라가 부른 값을 `.`·`$`로 받는다. 시작점은 발송기와 같은 `content` 템플릿이라 제목·헤더 안의 `{{ define "content" }}`가 렌더링되는 내용이다. `with`·`if`·`range`가 선언한 변수(`{{ with $mail := . }}`)도 메시지를 담으면 메시지다), 메시지를 담은 변수로 읽는 것 포함 — 을 읽거나(`Manager.ReadsVarying`. 모두에게 같은 제목을 읽는 헤더는 고정값이라 주소와 통수를 그대로 보인다), 다른 예시 구독자나 실제 받는 사람 최대 10명으로 렌더링하면 달라지면. 예: 구독자 속성으로 정한 제목에 따라 `From`·`Bcc`를 고르는 헤더). 그런 `Cc`·`Bcc`의 주소는 나열하지 않고 `mail.copiesPerSubscriber` 경고로 「구독자 정보에서 정해지는 주소가 함께 받고, 사람마다 달라 주소와 통수를 보일 수 없습니다」를 적는다 — 고정 `Cc`와 구독자별 `Bcc`를 함께 쓰면 고정 주소는 그대로 `mail.copies`에 나열하고 센다. 그런 `From`·`Reply-To`는 보내는 사람 줄 아래에 「사람마다 다르고, 보이는 것은 예시 구독자의 값」이라고 적는다(`sender_per_subscriber`). Cypress가 수신함에서 Cc를 확인한다.
- 합계 옆 숫자: `overlap`은 둘 이상의 리스트에 있는 사람 수, `excluded`는 일반 캠페인에서 리스트에 있지만 대상이 아닌 사람(차단·해지·더블 옵트인 미확인) 수다(동적 리스트의 구성원은 세지 않는다).
- 인원 쿼리 `axm-preflight-audience`(`queries/axm_preflight.sql`)는 **`next-campaigns`의 `eligible`과 배치 쿼리(`next-campaign-subscribers`, `-dynamic`)의 자격 규칙을 그대로 복사한 것**이다(일반 캠페인: 더블 옵트인은 확인됨만·그 밖은 해지가 아닌 사람 전부·동적 리스트는 멤버·차단은 항상 제외, 옵트인 캠페인: 더블 옵트인 리스트의 미확인만이고 동적 리스트는 대상 아님). 그 쿼리를 바꾸면 이 쿼리도 같이 바꾼다. `TestPreflightAudienceMatchesSend`가 경우별로 실제 `next-campaigns`와 배치 쿼리가 모으는 사람 수와 대조해 어긋나면 실패한다.
- 재개의 `remaining`은 「체크포인트 뒤의 지금 자격 있는 사람 − 이 캠페인 발송 원장에 이미 있는 사람」이다(체크포인트가 0이어도 원장을 본다. 재개가 아닌 시작은 원장을 보지 않는다). 예약 시각이 있는 일시정지 캠페인을 재개하면 상태 쿼리가 `scheduled`로 바꾸므로 창에 그 시각·시간대를 보이고(`mode`는 그대로 `resume`), 시각이 지났으면 `schedule.past` 경고가 나온다. `paused_at`은 감사 기록의 마지막 `campaign.pause`다. 그 뒤에 `campaign.start`·`campaign.schedule`이 있으면(재개했다가 발송기가 스스로 멈춘 경우) 감사 기록이 없는 정지이므로 캠페인의 마지막 변경 시각을 쓴다. 재개하면 상한(`max_subscriber_id`)이 다시 계산되므로 일시정지 중 리스트에 들어온 사람도 포함되고, 체크포인트 뒤에 있지만 이미 받은 사람은 발송기가 건너뛴다. 근삿값이라 화면은 「남은 **약** N명」으로 적는다(`TestPreflightRemainingMatchesResume`).
- 점검 줄(`checks`)은 `cmd/axm_preflight.go`의 작은 순수 함수가 정한다. `recipients.zero`(일반 캠페인은 `block`, 옵트인·재개는 `warn`), `lists.none`(`block`, 재개·옵트인 캠페인은 `warn` — 승인 시안 ①·A5대로 인원으로 막는 것은 아무에게도 가지 않는 일반 캠페인뿐이다), `schedule.past`(창을 연 뒤 예약 시각이 지나면 창이 1초마다 보는 시계로 같은 경고를 붙이고, 그 순간 누른 확인은 보내지 않고 경고를 먼저 보인다. 시계는 **서버 시각**이다: 응답의 `now`와 브라우저 시각의 차이를 더해 쓰고, 요청이 닿는 시간만큼 3초 일찍 경고한다. 브라우저 시계가 늦어도 그대로 믿지 않도록, 상태 변경도 창에서 온 요청(`updated_at`이 있는 것)이 DB 시각으로 예약 시각이 지난 캠페인을 예약하는데 창이 그 경고를 보이지 않았으면(`send_at_passed`가 없으면) 412로 거절하고, 창은 다시 불러와 경고를 보인다. API를 직접 쓰는 요청은 그대로다), `from.placeholder`(설치 예시값·`change-me` 계열·예시용으로 예약된 도메인·앞뒤 공백), `unsubscribe.missing`(이메일 메신저의 일반 캠페인에서 **예시 구독자로 렌더링한 메일**의 본문·대체 본문에 수신거부 주소가 없을 때, `Manager.HasUnsubscribeLink`. 발송기가 읽을 수 있는 **모든 상태**로 렌더링해 하나라도 링크가 없으면 경고하고(`manager.SendStatuses`: 예약 시각이 없으면 `running`, 있으면 `scheduled`와 `running` 둘 다 — 발송기는 캠페인을 `running`으로 바꾸기 전의 행으로 읽으므로 예약 캠페인의 처음 메일은 `scheduled`지만, 그때 DB가 `running`이 되어 발송 도중 재시작하면 남은 사람의 메일은 `running`으로 렌더링된다. 리뷰에서 재시작 뒤 12통 중 9통이 `scheduled`에만 있던 링크를 잃은 것을 재현했다), 발신 주소는 시작 때 정해지는 실제 주소로 넣는다. HTML 본문은 그 주소를 가리키는 `<a href>`가 있어야 하며(속성값·본문 글자는 세지 않는다) 일반 텍스트·대체 본문은 주소가 들어 있으면 된다. 실행되지 않는 조건문 안의 링크는 세지 않는다. 예시 구독자뿐 아니라 속성이 하나도 없는 예시 구독자와 실제 받는 사람 일부(발송과 같은 자격 규칙으로 고른, ID가 낮은 10명 — `axm-preflight-sample`, `axm-preflight-audience`와 같은 규칙)로도 렌더링해 한 사람이라도 링크가 없으면 경고한다. 렌더링이 안 되는 사람은 빼고 본다. **표본으로 통과를 내지는 않는다**: 통과는 `Manager.UnsubscribeOnEveryPath`(`internal/manager/axm_unsub_reach.go`)가 정한다. 캠페인을 발송기처럼 컴파일한 뒤(마크다운 변환, 템플릿 줄임 표기, HTML 이스케이프, 대체 본문까지 같다), 첫 실행 전에 그 파스 트리에서 **메일마다 달라질 수 있는 부분을 모두 들어내고**(구독자·변수·시각·메시지가 사람마다 렌더링하는 값(`.Body`·`.AltBody`, 그리고 제목 템플릿이 구독자·시각을 보거나 메시지를 넘길 때의 `.Subject` — 모두에게 같은 제목이면 `.Subject`로 고른 조건은 실제 가지를 따른다. 메시지를 담은 변수로 읽는 것(`{{ $mail := . }}` 뒤 `$mail.Subject`) 포함)을 보는 `if`·`with`, 모든 `range`, `.`이 아닌 값으로 부른 템플릿, 그리고 구독자·시각을 읽거나 그런 값을 받은 변수를 **찍는** 액션 — 예: `{{ or .Subscriber.Attribs.footer_url (UnsubscribeURL .) }}`) 남은 것을 발송기가 읽을 수 있는 상태마다 **실제로 렌더링**한다. 그래도 링크가 있으면 모두에게 있다. 캠페인 설정·상태처럼 모두에게 같은 조건은 실제로 가는 쪽으로만 간다 — 글자나 트리를 읽기만 하면 꺼진 푸터의 링크도 셌다. 들어낸 부분이 바깥 변수에 대입하면(`$x = …`), 또는 템플릿 어디서든 값을 제자리에서 바꾸는 함수(sprig의 `set`·`unset`·`merge` 계열, `call`)를 부르면 남은 결과를 믿을 수 없어 통과가 아니다(한 사람의 값이 그 함수로 나중에 찍히는 값에 실려 나갈 수 있다). 통과가 아니고 렌더링한 사람에게는 링크가 있으면 `unsubscribe.perSubscriber` 경고(「모든 받는 사람에게 있는지 확인할 수 없음」)다. 재개할 때 표본은 남은 사람(체크포인트 뒤, 이 캠페인 발송 기록이 없는 사람)에서 고른다. 사업자정보 푸터(LST-7)는 수신거부 링크를 넣지 않는다. 렌더링이 안 되면 줄을 내지 않는다), `recent.applied`(LST-65: 규칙이 켜져 있으면 발송 때 빼는 사람 수를 알리는 안내 줄, 경고가 아니다. 재개는 이미 뺀 수와 새로 걸리는 수, 규칙이 아무도 안 빼면 「없어 모두에게 보냅니다」). 추적 줄은 서버가 `tracking`으로 주고 화면이 LST-44의 문구로 만든다. 그 `tracking`도 같은 상태들과 실제 발신 주소로 렌더링한 점검을 **합친** 것이다: 한 상태에서라도 열람 픽셀이 없으면 열람 경고, 추적 안 되는 링크는 모든 상태의 것을 한 번씩 센다(한 보고서만 고르면 다른 상태의 링크 경고가 사라졌다). 합칠 때는 보고서에 실리는 주소 표본(20개)이 아니라 렌더링에서 센 링크 전체(`TrackingLinks.All`, 응답에는 실리지 않는다)를 쓴다 — 표본으로 합치면 20개 뒤의 상태별 링크가 빠졌다. **막는 것(`block`)은 넷이다**: 받는 사람 0명인 일반 캠페인, 리스트가 없는 일반 캠페인(이 둘은 승인 시안 A5대로 창에 그 이유 한 줄만 보인다), 규칙이 모두를 빼 보낼 사람이 없는 일반 캠페인(`recent.all`, LST-65: 이때는 다른 점검 줄도 보이고 단추는 「보낼 수 없음」), 상태 변경이 거절할 보내는 주소(`from.refused`, 아래 「보내는 주소 거절」 — 이때는 막는 줄을 맨 위에 두고 다른 점검 줄도 모두 보인다. 함께 고칠 것이기 때문이다). 나머지는 경고만 한다. 추적 줄은 추적되는 것만 통과로 적는다: 일반 텍스트는 「열람이 기록되지 않습니다」(안내), 링크가 없으면 클릭 통과 줄을 내지 않는다.
- 시험 발송을 했는지의 줄은 없다(시험 발송 기록은 LST-41 뒤).
- LST-127이 추가 정보·`<no value>`·본문 오류·발송 중 빠진 사람·발송 한도 줄을 더했다(아래 「발송 전 빠질 수신자·발송 한도 (LST-127)」). 모두 막지 않는다.

**「본 것과 같은 캠페인」**: `PUT /api/campaigns/:id/status`가 선택 값 `updated_at`을 받는다. 값이 있으면 상태를 바꾸는 트랜잭션 안에서 캠페인 행을 잠그고(`SELECT … FOR UPDATE`) 같은지 보며, 다르면 409(`campaigns.sendConfirm.changed`)를 돌려주고 아무것도 바꾸지 않는다. 창은 응답의 문자열을 **그대로** 돌려보낸다(시각은 마이크로초라 JS `Date`를 거치면 밀리초로 잘려 항상 409가 된다). 값이 없으면 전과 같다(API를 직접 쓰는 쪽은 그대로 동작. 다만 받는 리스트·받는 사람이 없는 일반 캠페인의 시작·예약은 LST-71부터 서버가 거절한다). 커밋 전까지는 트랜잭션의 연결 하나로만 읽는다(상태·예약 시각을 잠근 행에서 읽고, 캠페인 전체는 커밋 뒤에 읽는다). 예약 시각이 지났는지(412 판정)는 행 잠금을 얻은 **뒤** `clock_timestamp()`로 본다 — `NOW()`는 트랜잭션 시작 시각이라, 다른 트랜잭션이 행을 잡고 있는 동안 예약 시각이 지나면 기다리기 전 시각으로 판정해 경고 없이 보냈다. 트랜잭션을 연 채 `GetCampaign`으로 두 번째 연결을 잡으면, 발송기가 잠금용 연결을 쥔 작은 연결 풀(최대 2)에서 상태 변경이 멈춘다(`TestCampaignStatusOneConnection`). 이 비교는 상태 규칙 검사(예약 시각이 없으면 예약 불가 등)보다 먼저 하므로, 그 사이 예약이 풀린 캠페인도 400이 아니라 409다. 409면 창이 다시 불러오고(이어지는 확인은 다시 읽은 `mode`로 `running`/`scheduled`를 정해 보낸다 — 그 사이 예약이 풀리거나 생긴 캠페인을 옛 상태로 요청하지 않는다) 창 제목을 「캠페인이 그 사이 바뀌었습니다」로 바꾸고(승인 시안 A7, 따로 배너는 없다) 바뀐 인원을 제자리에 「이전: N명」으로 보이며(리스트별, 그리고 합계·재개의 남은 수) 다시 확인을 받는다. 이 창에는 캠페인과 받는 사람 줄만 있고, 메일 제목·보내는 사람·보내는 때 줄은 바뀐 것만 「이전: …」과 함께 나온다. 알려진 틈: ① 최근 발송 규칙은 별도 테이블이라 규칙만 바뀐 것은 못 잡는다(안내 줄일 뿐이다) ② 리스트 구성원이 바뀌는 것은 캠페인 `updated_at`에 안 잡힌다(숫자는 「센 시각의 값」이라고 창에 적고, 시작 때 차단·해지는 다시 반영된다) ③ 일시정지 직후 발송기가 진행 수를 한 번 더 적으면 `updated_at`이 바뀌어 재개가 드물게 409가 될 수 있다(창이 다시 불러오면 통과한다). 점검이 고장 난 경우(응답 없음 등)에는 창의 「보내기 전 점검」 상자에 이유와 「다시 시도」 단추가 나오고(승인 시안 A6), 「인원 확인 없이 진행」 단추로 갈 수도 있다. 그 요청은 `updated_at` 없이 간다.

**확인 직전 다시 읽기**: 확인을 누르면 상태를 바꾸기 전에 preflight를 한 번 더 읽어, 창에 보이는 것(인원·리스트별 인원·제목·보내는 사람·참조·예약 시각과 시간대·점검 줄·추적)이 달라졌으면 보내지 않고 바뀐 창을 먼저 보인다. 캠페인 `updated_at`에 잡히지 않는 변화(공유 템플릿 수정, 리스트 구성원 변화)를 위한 것이다. `updated_at`이 바뀌었으면 「캠페인이 그 사이 바뀌었습니다」, 아니면 부제가 「점검 결과가 바뀌어 다시 불러왔습니다」다. 메일마다 다를 수 있는 봉투의 **그 부분만**(`varies`: `subject`·`from`·`reply_to`·`cc`·`bcc` 중 실제로 달라지는 것, 예: 제목에 `{{ .Campaign.UpdatedAt }}`이면 `subject`) 값을 비교하지 않는다(값을 비교하면 매번 바뀐 것으로 보여 보낼 수 없었다). 나머지(고정 Bcc 등)는 그대로 비교한다. `Cc`와 `Bcc`는 따로 본다. 무엇이 달라지는지는 템플릿 글자를 읽어 짐작하지 않고 **두 시점에 렌더링해 본다**(`envelopeVaries`: `Date`·`now` 함수의 시계와 캠페인 시각을 모든 자리가 바뀌도록 옮기고, 발송기가 읽을 수 있는 상태마다). 그래서 렌더링되지 않는 SMTP 헤더에 `{{ Date … }}`라고 쓰여 있어도 달라지지 않고, `{{ .Subject }}`로 시각이 든 제목을 받는 헤더는 달라진다. 비교에 쓰는 참조 주소는 헤더마다의 목록(`copy_lists`)이라, Cc와 겹치는 Bcc 주소가 빠지지 않는다. 점검 실패 창의 메일 제목은 마지막으로 읽은 실제 제목이다. 한 번도 못 읽었으면 제목 칸(승인 시안 A6)에 「확인할 수 없습니다」라고 적는다 — 캠페인이나 SMTP 서버의 `Subject` 헤더가 제목 필드를 바꿀 수 있고 그것은 서버만 안다. 다시 읽기 비교에는 리스트 이름도 들어간다. 다시 읽기가 실패하면 보내지 않고 점검 실패 창(승인 시안 A6: 다시 시도, 인원 확인 없이 진행)으로 바꾼다. `updated_at`만 바뀐 경우는 서버의 409가 잡는다. 바뀐 창은 줄의 글자뿐 아니라 그 아래 안내(구독자별 보내는 사람, 제목 안내, 시간대)가 달라져도 그 줄을 보인다. 바뀐 창의 「보내는 때」 비교는 벽시계 시각과 시간대를 함께 본다(같은 14:30이라도 뉴욕과 LA는 다른 순간이다).

**보내는 주소 거절(LST-49)**: 발신자 정책이 꺼진 초안은 상태 변경이 보내는 주소를 검사한다(자리표시자, 보내는 주소 목록 밖, 목록이 있을 때 `From` 헤더 — `checkFromAllowed`). 창도 같은 검사를 해 걸리면 `from.refused`(막음)로 「보내는 주소를 바꿔야 보낼 수 있습니다」를 보인다. 목록의 다른 표기(다른 표시 이름)와 맞는 주소는 상태 변경이 목록의 표기로 바꿔 보내므로, 창도 그 표기로 보이고 렌더링한다. LST-49가 같은 이름의 `placeholderFrom`을 더해 창의 설치 예시값 판정은 `stockFrom`이 되었고, `from.placeholder`는 둘 중 하나에 걸리면 경고한다.

**저장 순서**: 캠페인 화면은 단추를 누르면 먼저 저장하고(실패하면 창을 열지 않는다) 저장된 캠페인으로 점검한 뒤 창을 연다. 확인하면 상태만 바꾼다. 그래서 창에서 취소해도 편집 내용은 저장돼 있다(LST-48 승인 시안의 결정). 저장 알림은 보내지 않고 창을 닫을 때 뜬다. LST-44(#33)의 시작 확인은 이와 달리 화면 값으로 묻고 확인한 뒤에야 저장해, 취소하면 아무것도 저장하지 않았다. LST-48이 이 순서(저장 → 창)로 바꿨다. 이 통일은 이강주가 확정했다(11/22): 확인 창 앞에서 고친 내용을 먼저 저장하고, 취소는 발송만 취소한다. #33의 추적 꺼짐 경고도 이 창의 점검 줄이라 같은 동작이다(`campaign-tracking-check.cy.js`가 취소 뒤 고친 제목이 저장돼 있고 초안인지 본다). 상태 변경 요청이 가는 동안에는 창을 닫을 수 없다(Esc·바깥·취소). 닫으면 응답을 잃어 화면이 캠페인이 시작·예약된 것을 모른다.

**시간대**: 창은 예약 시각을 **캠페인 화면에서 고른 시간대**(LST-50, `attribs.axm_send_tz`, preflight의 `send_tz`)로 보인다. 저장된 시간대가 없으면 시간 선택기처럼 한국 시간이다. 시간대 이름과 오프셋을 적고(「America/New_York · UTC-5 · 예약할 때 고른 시간대」), 그 시간대가 한국 시간(UTC+9)이 아니면 같은 순간의 한국 시각을 한 줄 더 붙인다. 브라우저의 시간대와는 무관하다.

**속도**: 리스트별 인원, 합계, 중복, 제외를 같은 구독 관계에서 한 번에 집계한다. 재개에선 체크포인트 뒤 수신자 중 발송 원장이나 후속 발송 기록에 있는 사람을 한 번씩 뺀다. 동적 리스트 전체를 집계할 때 기준 리스트가 작으면 그 구독자의 속성만 검사한다. 기준 리스트가 넓고 검증된 조건이 단일 같음이면 키와 값을 한 번 준비해 재사용한다. 발송 배치에서 함수에 조회 상한을 넘기면 그 상한에서 멈추는 경로를 쓴다. 마이그레이션 `v6.2.1-axm.18`은 구성원 조회 함수만 바꾼다. 창은 읽는 동안 로딩을 표시하며 닫으면 요청을 끊는다.

**CI**: `axm-image.yml`의 브라우저 시험 단계는 시험 수신함(Mailpit, `127.0.0.1:1025`/`8025`)을 띄우고 앱의 SMTP를 그리로 돌린다. 로컬 검사 도구(`scripts/axm/axm`, LST-51)도 e2e 때 같은 수신함을 띄우고(`start_mail`, TLS 없음) `CYPRESS_mailpitUrl`을 넘긴다. `test-map.json`에 이 창의 spec과 파일 규칙이 있다. `campaign-send-confirm.cy.js`는 창이 센 4명이 실제로 한 통씩 받았는지를 수신함에서 확인한다(`CYPRESS_mailpitUrl`, 없으면 실패).

**업스트림을 따라갈 때 볼 곳**: `Campaign.vue`의 `startCampaign()`과 템플릿의 `b-modal`, `Campaigns.vue`의 시작·재개·예약 아이콘 세 줄(`confirmSend`)과 `b-modal`, `UpdateCampaignStatus`(`cmd/campaigns.go`, `internal/core/campaigns.go`의 `updated_at` 비교). 새 파일은 `axm_preflight.*`(Go·SQL), `CampaignSendConfirm.vue`, `send-confirm.js`와 `i18n`의 `campaigns.sendConfirm.*`.

**예약된 캠페인을 고쳐 저장하면 다시 점검한다 (LST-67)**: 예약(`scheduled`) 캠페인은 저장 뒤에도 시각이 되면 아무 점검 없이 나갔다(LST-66 표 2). 이제 `PUT /api/campaigns/:id`가 상태 `scheduled` 캠페인을 `Core.UpdateScheduledCampaign`으로 저장한다. **어디서 막나**: 저장할 때다(고친 사람이 화면 앞에 있고, 발송 시각에는 아무도 없으며, 발송 시각에 막을 수 있는 「받는 리스트 없음·받는 사람 0명」은 막아도 한 통도 안 나가므로 얻는 것이 없다). 발송 시각 점검은 넣지 않았고, 수정하면 초안으로 되돌리지도 않는다(오타 하나에 예약이 풀려 안 나가는 사고와 API 클라이언트가 같은 일을 겪어서). 일시정지 캠페인은 저장 때 새로 하는 것이 없다(재개 창을 거친다).
- 저장한 결과가 **일반(regular) 캠페인이고 여전히 `scheduled`**이면 같은 트랜잭션에서 `axm-preflight-has-recipient`로 유효한 리스트와 발송 가능한 수신자가 하나라도 있는지 확인한다. 일반·동적 리스트의 대상 조건과 체크포인트·기발송·후속 보류 제외는 점검 집계와 같다. 저장과 확인 창은 `cmd/axm_preflight.go`의 `audienceBlock`을 함께 쓴다. 저장에서 막음이 나오면 400(`campaigns.recheck.noLists`·`campaigns.recheck.zero`)으로 거절하고 **아무것도 저장하지 않는다**(롤백, 예약은 고치기 전 그대로). 옵트인 캠페인은 창에서도 경고뿐이라 거절하지 않는다. 시각을 지워 저장하면 초안이 되므로 판정하지 않는다. LST-65가 「제외하고 나니 0명」을 막음에 넣으려면 `audienceBlock` 한 곳을 고치면 저장 판정도 따라간다.
- 저장과 수신자 존재 확인은 한 트랜잭션·한 연결이다. **캠페인 행을 먼저 잠근 뒤** 리스트를 바꾸고 그 결과를 확인한다. 두 편집이 겹치면 두 번째 편집은 첫 번째가 끝난 뒤 자기 리스트를 반영하고 점검한다. 저장 응답의 캠페인과 대상 리스트도 같은 트랜잭션에서 읽어, 각 편집기는 자신의 저장 버전으로 재점검을 비교한다. 발송기(`next-campaigns`)도 집계를 끝낸 뒤 같은 행 버전을 잠글 수 있을 때만 캠페인을 가져간다. 편집 중인 행이나 그 사이 바뀐 행은 다음 스캔에서 다시 보므로, 예약 연기를 저장한 뒤 옛 시각·제목으로 발송하지 않는다. 발송기가 먼저 집어 `running` 등이 됐으면 저장은 400(`campaigns.cantUpdate`), 예약이 풀렸으면 409(`campaigns.sendConfirm.changed`)다. 연결 1개짜리 풀에서도 점검은 자기 연결만 쓴다(`TestScheduledSaveOneConnection`). `AXM_PREFLIGHT_BENCH=400000`으로 실행하는 `TestPreflightSpeed`는 일반 리스트 한 개·두 개, 일반과 동적 리스트 혼합, 절반 발송 후 재개의 네 구성에서 집계와 저장을 각각 다섯 번 재며, 실행마다 1초 기준을 적용한다.
- 재개와 예약 재점검은 체크포인트 뒤의 사람 중 발송 원장이나 후속 발송 기록에 없는 사람(`remaining`)을 센다. 보낸 수와 체크포인트가 모두 0이어도 원장에 기록된 사람은 뺀다. 이미 받은 사람만 남긴 저장은 「받는 사람 0명」으로 거절된다. 재예약 점검은 `resumed: true`와 남은 인원을 돌려준다. 예약 재점검은 제목에 남은 인원을 쓰고 A1의 리스트별 인원과 점검 줄을 보여 준다. 일시정지 상태에서 여는 재개 창의 진행 표시가 쓰는 보낸 수는 남아 있는 발송 원장·후속 발송 기록에서 중복을 뺀 건수와 원장 삭제 때 남긴 캠페인별 건수를 합산한다. 저장된 카운터가 더 크면 그 값을 쓴다. `.20` 업그레이드 전에 발송을 시작한 캠페인은 그 전에 삭제된 원장 기록이 있을 수 있다. 이 경우 `sent_is_minimum: true`와 `sent`를 반환하고 화면에 `≥`를 붙여 확인 가능한 최소 발송 수를 표시한다. 삭제 집계에는 수신자 식별 정보가 없으므로 체크포인트 뒤 원장이 정리되면 기존 발송기가 그 사람을 다시 대상으로 잡을 수 있고 `remaining`에도 포함된다. LST-72부터 보존 정리가 그런 기록을 지우지 않는다(아래 「보존」 절). 이 한계는 그 이전에 이미 지워진 기록에만 남는다(운영은 보존 정리가 처음 지울 수 있는 2027-11 전이라 없음).
- 예약 캠페인에서 마지막 리스트를 지우고 저장하면 「잘못된 리스트 ID」 대신 `campaigns.recheck.noLists`가 나온다.
- **경고는 서버가 거절하지 않고 화면이 다시 보인다**: `GET /api/campaigns/:id/preflight`가 `scheduled`도 받는다(`mode: "scheduled"`, `schedule.past` 줄 없음, 나머지 점검 줄은 예약과 같다). 편집 화면은 저장 응답의 상태가 `scheduled`이면 `axm-preflight-audience`가 정확히 집계한 인원이 포함된 점검을 읽어 경고·막음이 하나라도 있으면 확인 창을 「저장 뒤 재점검」 모양(`CampaignSendConfirm.vue`의 `review`)으로 연다: 「확인 — 예약 유지」(닫기만) / 「예약 해제하고 고치기」(`PUT status=draft`). 모두 통과면 창 없이 알림 한 줄(`campaigns.recheck.passed`). 점검을 못 읽으면 창의 오류 상태(「저장은 됐습니다…」)다. 거절은 앱의 기존 빨간 알림으로 보인다. 시작·예약 단추는 초안·일시정지를 저장하므로 이 길을 타지 않는다.
- 재점검 창은 편집 화면에서 저장한 `updated_at`으로 조회 성공과 재시도를 확인하고 예약 해제 요청에도 같은 값을 보낸다. 서버는 점검을 읽는 동안 캠페인 버전이 바뀌면 409를 반환한다. 편집 화면은 이 응답을 받거나 다른 세션의 예약을 유지하면 캠페인을 다시 불러온다. 다른 편집자가 캠페인을 바꾸거나 먼저 예약을 해제하면 창을 닫고 편집 화면이 최신 캠페인을 다시 불러온다. 일시정지 상태에서 여는 재개 창의 진행 행은 LST-72 전에는 원장이 정리된 수신자가 같은 메일을 다시 받을 수 있음을 알렸으나, 보존 정리가 그런 기록을 지우지 않게 되어 그 문장을 뺐다(`campaigns.sendConfirm.remaining`). 원장 보존 정리는 부모 캠페인 행이 잠긴 기록을 건너뛰고 잠금을 잡을 수 있는 기록으로 배치를 채운다.
- **남는 한계(저장 시점에 잡히지 않는 것)**: 캠페인을 고치지 않았는데 바뀌는 것(공유 템플릿 수정, 리스트 구성원 변화, 설정 변경)은 LST-71이 아래 「예약 발송 안전 보강」대로 일부만 막는다. API로 예약 캠페인을 고치는 클라이언트는 0명·리스트 없음일 때 400을 새로 받고, 경고는 응답에 싣지 않는다(`GET preflight`로 읽는다).
- 연결 리스트가 모두 삭제된 일반 예약 캠페인은 LST-71부터 발송 시각에 예약에서 빠진다(아래).
- **업스트림을 따라갈 때 볼 곳**: `UpdateCampaign`(`cmd/campaigns.go`)의 `cm.Status == scheduled` 분기와 `Core.UpdateCampaign`/`updateCampaignArgs`(`internal/core/campaigns.go`; `update-campaign` 쿼리의 인자가 늘면 `updateCampaignArgs` 한 곳을 고친다), `Campaign.vue`의 `recheckScheduled()`.

## 예약 발송 안전 보강 (LST-71)

LST-66·67이 남긴 네 가지다. 항목마다 **막을지·안내할지**를 정했다. 화면은 바뀌지 않고, 거절은 앱의 기존 빨간 알림으로 보인다.

1. **시작·예약을 서버가 막는다 (LST-66 표 3).** `PUT /api/campaigns/:id/status`가 일반(`regular`) 캠페인을 초안에서 시작·예약할 때(그리고 예약으로 되돌릴 때) 받는 리스트가 없거나 그 리스트에 보낼 사람이 없으면 400(`campaigns.start.noLists`·`campaigns.start.zero`)으로 거절한다. 확인 창을 거치지 않은 API 호출도 같다. 발송 기록이 없는 초안은 **발송 원장을 읽지 않는** 쿼리(`axm-preflight-listed-recipient`: 남아 있는 리스트와 그 위의 발송 대상자 한 명)로 본다 — 원장을 못 읽어도 평범한 초안은 시작할 수 있다는 LST-65의 약속(`TestStatusWithUnavailableSendLedger`)을 지키기 위해서다. 최근 제외 규칙이 있거나 발송 이력이 있으면 이전처럼 점검 집계(`checkStatusAudience`, `campaigns.recheck.*`)로 본다. 옵트인 캠페인과 일시정지 재개는 이전처럼 사람 수로 막지 않는다. 막는 이유: 이 경우 보내는 것도, 알려 줄 사람도 없다.
2. **예약 시각에 보낼 사람이 없으면 예약에서 뺀다.** 시각이 된 일반 예약 캠페인에 보낼 사람이 없으면 발송기(`next-campaigns`)는 상태를 그대로 두고 다음 스캔마다 다시 읽었다. 연결 리스트가 모두 삭제된 캠페인이 `scheduled`로 영원히 남고, 나중에 누가 구독하면 새 예약 없이 그 사람에게 나갔다(후속 캠페인은 `FinishEmptyFollowup`이 같은 이유로 끝내 왔다). 이제 `store.NextCampaigns`가 방금 읽은 예약 캠페인에 `axm-revert-empty-scheduled`를 적용해 **발송 기록이 없는 캠페인은 `draft`로**, 이미 시작했다가 재개된 캠페인은 **리스트가 하나도 남지 않았을 때만 `paused`로** 돌리고(그 밖에 남은 수는 발송 원장 규칙이 정하므로 건드리지 않는다), 감사 기록에 시스템이 한 `campaign.unschedule`(사유 `no_recipients`)을 남기고 로그에 한 줄 쓴다. 후속 캠페인·동적 리스트가 있는 캠페인(발송기가 0명으로 끝낸다)·옵트인은 대상이 아니다. 행이 잠겼거나 그 사이 바뀌었으면 건드리지 않고 다음 스캔에서 다시 본다. 되돌린 뒤에는 초안이므로 사람이 리스트를 고치고 다시 예약해야 나간다. **끝냄(`finished`)이 아니라 초안으로 돌리는 이유**: 한 통도 안 나간 캠페인이 「완료」로 보이면 나간 줄 안다. 이 일은 사람이 알아채야 하므로 감사 기록에 남는다.
3. **예약 뒤 따로 바뀌는 것.**
   - **공유 템플릿(막음)**: `PUT /api/templates/:id`는 그 템플릿으로 나가는 예약 일반 캠페인(템플릿을 쓰는 것, 그리고 기본 템플릿이면 템플릿이 없어진 것)의 메일에서 **수신거부 링크가 사라지면** 400(`templates.scheduledUnsubscribe`, 캠페인 이름과 번호를 보인다)으로 거절한다. 링크는 확인 창과 같은 렌더링(발송기가 읽는 모든 상태 × 예시 구독자·속성 없는 구독자)으로 판정하고, 새 본문으로 렌더링했을 때만 사라지는 캠페인만 센다 — 이미 링크가 없는 캠페인은 템플릿 수정을 막지 않는다. 막는 이유: 저장하는 사람은 그 캠페인을 보고 있지 않고, 수신거부 링크는 확인 창에서 경고뿐이라도 템플릿 수정으로 **몰래** 없어지면 안 되는 것이다. 열람 픽셀·추적 링크 같은 경고 수준 점검은 판정하지 않는다. 템플릿의 기본 지정 변경·삭제는 이번에 판정하지 않는다(남는 한계).
   - **발송 설정(막음)**: 설정의 보내는 주소 목록(`axm.from_addresses`)을 다른 목록으로 바꿔 예약 캠페인의 From이 새 목록에서 빠지면(옛 목록에 있던 주소만 센다) 설정 저장을 400(`settings.scheduledFrom`)으로 거절한다. 목록을 처음 켜거나 비우는 것, 계정 발신(`axm.sender_domains`)이 켜져 있어 목록이 쓰이지 않는 경우는 판정하지 않는다 — 그 전에 예약한 캠페인은 이전처럼 나간다. 전체 저장·키별 저장 둘 다 같다. 그 밖의 설정(SMTP·추적·푸터 등)은 판정하지 않는다.
   - **리스트 구성원(안내만, 2번이 마지막 보루)**: 구독·해지·가져오기·삭제는 늘 일어나므로 저장을 막지 않는다. 예약 시각에 아무도 없으면 2번이 예약에서 뺀다. 그 전에 줄어든 인원은 캠페인을 열 때의 재점검(LST-67)과 확인 창이 보인다.
4. **초안·일시정지 저장을 잠그고 한다.** 핸들러가 읽은 상태는 잠금이 아니라서, 읽은 뒤 다른 요청이 예약하거나 발송기가 시작한 캠페인에 초안용 저장이 잠금 없이 써 들어갔다(예약 저장의 재점검을 건너뛰거나, 보내는 중인 캠페인의 본문·리스트를 바꾼다). `PUT /api/campaigns/:id`가 초안·일시정지를 `Core.UpdateDraftCampaign`으로 저장한다: 행을 `FOR NO KEY UPDATE`로 잠근 한 트랜잭션에서, 읽었던 상태와 다르면 아무것도 쓰지 않고 거절한다(그 사이 예약됨 → 409 `campaigns.sendConfirm.changed`, 편집 화면이 다시 불러온다. 이미 발송 중·끝남·취소 → 400 `campaigns.cantUpdate`). 최근 제외 규칙을 같이 저장하는 길은 이미 잠금 아래에서 살아 있는 상태를 다시 읽는다.

시험: `cmd/axm_scheduled_guard_db_test.go`(상태 거절 표, 예약 해제, 잠금 경합, 템플릿·보내는 주소 판정).

## 캠페인 복제 시 받는 리스트 (LST-59)

캠페인 목록의 복제 단추는 이름 한 줄이 아니라 복제 창(`CampaignCloneForm.vue`)을 연다. 복제본은 원본의 받는 리스트를 따라가지 않는다. 사고(11/23 #59→#60)가 「아무것도 안 해도 원본 리스트가 따라온다」에서 났기 때문이다.

- 창이 열리면 **받는 리스트가 비어 있고** 하나 이상 고르기 전에는 「복제」가 꺼져 있다. 원본의 리스트는 이름·인원과 함께 적혀 있고 「원본과 같은 리스트로」를 누르면 채워진다(볼 수 있는 리스트만).
- 리스트를 고르면 LST-34 미리보기(`POST /api/campaigns/recent-exclude/preview`, 범위 「고른 캠페인」 = 원본 하나, 30일)를 읽어 「N명 중 M명이 원본을 최근 30일 안에 이미 받았습니다」를 보인다. 원본이 일반 캠페인이 아니면 줄이 없다. 적용할 제외 규칙이 없고 M이 0이면 회색 줄 「최근 30일 안에 원본을 받은 사람이 없습니다」(`data-state="none"`)를 보이고, 0이든 아니든 줄에 「원본 하나의 최근 30일 발송 기록만 센다」(`campaigns.clone.receivedScope`)를 덧붙인다(LST-69). 못 읽으면(실패·400) 「확인하지 못했습니다」를 적는다.
- **인원 조회는 복제를 막지 않는다.** M > 0이고 규칙 없이 복제할 때 단추 글은 「그대로 복제」다. 숫자는 발송 기록이 있는 30일까지만 본다: 30일보다 오래된 원본, 삭제된 캠페인의 기록, 12개월이 지난 기록은 0으로 나온다. API로 직접 만드는 캠페인은 이 창을 거치지 않는다.
- **규칙 선택(LST-65)**: 창은 「최근에 받은 사람 제외」 라디오를 더한다 — 「원본의 규칙을 이어받기」(원본에 규칙이 있을 때, 기본), 「원본을 받은 사람은 빼고 보내기」(복제본 규칙 = 고른 캠페인 [원본]·30일, 기본 해제), 「규칙 없이 복제」(원본에 규칙이 없을 때 기본). 복제본을 만든 뒤 화면이 `PUT /api/campaigns/:id/recent-exclude`로 규칙을 저장하며, 저장이 실패하면 복제본은 남고 오류 알림을 띄운다. 원본의 규칙을 읽는 동안에는 「복제」를 잠근다. 읽지 못하면 다시 시도하거나 복제본에 적용할 제외 방식을 직접 고를 수 있다. 수신자 인원 조회는 복제를 막지 않는다.
- 발송 전 확인 창(LST-48)은 그대로다: 시작 직전에 리스트별 인원·합계를 한 번 더 보인다. 「이 리스트는 최근 다른 캠페인이 보냈다」 줄은 없다(LST-58 C2, 이 태스크 밖).
- 서버는 리스트 0개 초안을 계속 400으로 거절한다. 복제 로직(`Campaigns.vue` `cloneCampaign`)은 `lists`만 창에서 고른 것으로 바꿨다.
- **기본값은 빈 리스트로 확정이다**(운영자 답 11/24: 복제할 때는 보통 새로 리스트업해 CSV를 붙여 보내고, 11/23 #60은 발송 대상 리스트를 잘못 골랐다가 나중에 알고 취소한 것). 원본 리스트를 미리 채우는 쪽으로 바꾸려면 `CampaignCloneForm.vue` 맨 위의 `PREFILL_ORIGINAL_LISTS`를 `true`로 하면 되지만, 지금은 바꾸지 않는다.
- 업스트림을 따라갈 때 볼 곳: `Campaigns.vue`의 복제 아이콘(`cloneAsk`)과 `cloneCampaign`. 시험은 `campaign-clone-lists.cy.js`(CI 목록에 있음).

## 가져오기 → 캠페인 이음새 (LST-63)

운영자의 앞 단계는 「새 리스트 → CSV 가져오기 → 그 리스트로 캠페인」이다. 이음새 세 곳이 조용해서(11/23 #60 사고의 입구: 이미 보낸 리스트에 새 CSV를 다시 넣고 그 리스트로 보냄) 화면에서 이어 준다. 시안 v1(권장안)을 승인받고 만들었다.

- **가져오기 화면(`Import.vue`)**: 리스트 칸 이름은 「받을 리스트」, 옆에 「새 리스트」 단추(`$canCreateList()`일 때)가 `ListForm.vue` 를 창으로 연다. 만든 리스트는 칸에 더해진다. `ListForm`의 `forImport` 모드는 이름·유형·옵트인·태그·팀을 받고 기본 열 묶음의 활성 정적 리스트를 만든다. 리스트를 안 골랐으면 업로드 단추 옆에 이유 글(`import-need-list`)이 있다.
- **이미 쓴 리스트 알림**: 고른 리스트 중 캠페인이 보냈거나 보내는 중이거나 예약된 것이 있으면 `ImportUsedLists.vue`(결과 상자와 같은 `b-message` + 표, 왼쪽 정렬)가 캠페인 번호·이름·날짜·인원을 보인다. **막지 않는다**: 확인 창도 없고 업로드는 켜진 채다. 알림의 「새 리스트 만들기」만 이미 쓴 리스트를 선택에서 빼고 새 리스트로 바꾼다. 조회가 실패하면 상자를 안 보인다(가져오기는 된다). API로 직접 하는 가져오기에는 알림이 없다.
- **끝난 화면**: 성공한 구독 가져오기가 1행 이상을 처리했고 사용자에게 캠페인 관리 권한이 있으면 주 단추가 「이 리스트로 캠페인 만들기」다. `status.axmLists` 로 `/campaigns/new?list_id=` 를 연 뒤 그 번호의 가져오기만 지운다. 그사이 다른 CSV를 가져오기 시작했다면 새 상태를 보여 주고 완료될 때까지 조회를 이어간다. 로그와 화면에서 보낸 행 수는 가져오기 번호에 맞춰 표시한다. 「완료」(`data-cy=import-done`)는 보조 단추다. 그 리스트가 이미 쓴 리스트면 같은 경고 상자를 단추 위에 다시 보인다. 중지 요청이 접수된 가져오기는 이미 반영한 행을 보존하고 `stopped` 상태로 끝난다. 실패·중지·차단 목록 가져오기는 「완료」만 표시한다.
- **리스트 표(`Lists.vue`)**: 「보낸 캠페인」 열(`list-campaigns`)이 가장 최근 캠페인 `#번호 이름`, 날짜·인원, 더 있으면 「외 N개」(툴팁)를 보인다. 쓰지 않았으면 `—`. 동적 리스트도 같다.
- **API** `GET /api/lists/campaigns?list_id=…`(반복, 최대 200): 리스트마다 최신 5개와 전체 개수(`total`). 읽기 전용이고 스키마·마이그레이션이 없다(`queries/axm_list_usage.sql`). 읽을 수 있는 리스트만 답하고(나머지는 조용히 뺌), 캠페인 번호·상태·인원·날짜는 그 리스트를 볼 수 있는 사람 모두에게, **이름은 `campaigns:get`/`campaigns:get_all` 이 있는 사람에게만** 준다(시안 ③ 승인).
- **세는 법**: 인원 M은 `campaigns.sent`(그 캠페인이 실제로 보낸 수)다. 발송 기록 표로 「이 리스트 사람 중 받은 수」를 세지 않는다(12개월 보존·삭제된 구독자로 줄고 큰 리스트에서 느림). 여러 리스트로 보낸 캠페인의 M은 이 리스트만의 수가 아니라 캠페인 전체라서 「(리스트 N개 합계)」를 붙인다. **초안은 세지 않는다**: 예약됨·발송 중은 세고, 일시 중지·끝남·취소는 `sent > 0` 일 때만 센다(도중 취소도 일부는 받았다).
- 재가져오기 경고는 `include_count=true`로 현재 리스트 회원 수를 `subscriber_lists`에서 읽는다. 경고에서 「새 리스트 만들기」로 교체할 때는 선택한 전체 리스트의 캠페인 이력을 다시 확인한 뒤, 사용 이력이 있는 리스트를 빼고 새 리스트를 넣는다. 이력 확인이 끝날 때까지 업로드 단추가 잠긴다.
- 업스트림을 따라갈 때 볼 곳: `Import.vue` 의 리스트 칸·`openNewList`/`onNewList`·끝난 화면 단추 줄·`loadUsedLists`/`loadDoneUsed`, `Lists.vue` 의 열과 `loadCampaignUse`, `ListForm.vue` 의 `finished` 인자(만든 리스트)와 `forImport`. 시험: Go `cmd/axm_list_usage_db_test.go`, Cypress `import-campaign-flow.cy.js`(CI 목록에 있음). 기존 spec 의 「완료」 단추는 `data-cy=import-done` 으로 잡는다(주 단추가 바뀌므로).

## 최근에 받은 사람 제외가 실제 발송에서 빼게 (LST-65)

결정(이강주 11/24 (가), 계획 승인 11/24, 시안 v2 승인 11/25): 「최근에 받은 사람 제외」를 켜 두면 발송 때 실제로 뺀다. 지금까지(LST-34)는 미리보기와 저장뿐이었다.

**동작.** 발송기(`cmd/manager_store.go` `NextSubscribers`)가 규칙이 있는 일반 캠페인의 배치를 읽을 때마다 `axm_recent_received(캠페인, 배치 ID들)`로 판정한다: 그 사람이 범위(전사 / 캠페인의 지금 리스트 팀 태그 / 고른 캠페인 중 남은 일반 캠페인, 자기 자신 제외) 안 캠페인의 `axm_campaign_sends` 기록을 최근 N일 안에 가졌으면 뺀다. 이 캠페인이 이미 보낸 사람은 세지 않는다(재시작 때 같은 배치를 다시 읽어도 뒤늦게 빠지지 않음). 기준 시각은 **배치를 읽는 순간**이라 예약 캠페인은 예약 시각에 다시 센다.
- **한 번 빠지면 그 캠페인에서 계속 빠진다**: 판정에 걸린 사람은 `axm_campaign_recent_holds(campaign_id, subscriber_id, held_at)`에 남고(캠페인·구독자 삭제 시 함께 삭제), 이후 읽기에서는 원장이 만료되거나 일시정지로 기간이 지나도 판정과 상관없이 뺀다. 그래서 재개·재시작 때 「아까는 빠졌는데 지금은 받는」 사람이 없다. 새로 읽는 사람은 그때 다시 센다.
- **발송기는 `axm_recent_rule_on(캠페인)`으로 저장된 규칙을 확인한다.** 일반 캠페인에 규칙 행이 있고 후속 캠페인(LST-47)이 아니면 holds를 적용한다. 「고른 캠페인」이 전부 지워지면 새 원장 일치 건은 0명이 되며, 기존 holds는 유지한다. 후속 캠페인의 규칙 저장 요청은 400으로 거절한다. 업그레이드 전에 후속 캠페인에 규칙 행이 있었어도 발송과 확인 창에는 적용되지 않는다.
- 규칙이 적용되는 캠페인은 한 번에 최대 500명을 조회한다. 설정한 배치 크기가 이보다 작으면 그 값을 쓴다. 규칙 없는 일반·옵트인·후속 캠페인은 설정한 값을 쓴다. 이강주가 11월 27일 승인한 성능 기준은 **500명 배치당 50ms**다.
- 한 배치의 제외 대상은 같은 DB 스냅샷에서 정한다. 새 제외가 256명 이상이면 두 쓰기, 384명 이상이면 세 쓰기까지 기록을 나눠 저장한다. 쓰기 수는 DB 연결 상한을 넘지 않으며 각 쓰기는 서로 다른 캠페인 참조 행을 사용한다. 캠페인과 구독자를 삭제하면 외래 키로 해당 제외 기록까지 지워진다. 모든 쓰기가 성공한 뒤에만 보낼 대상을 반환하고, 먼저 확정한 제외는 다른 쓰기가 실패해도 다음 시도에서 유지한다.
- 일반 리스트는 체크포인트 뒤에서 목록별 후보 상한을 먼저 적용한 뒤 중복을 제거하고 전체 배치 상한을 적용한다. 각 목록의 상한 밖에 있는 ID에는 그 목록 안에만도 상한만큼 앞선 ID가 있으므로 전체 배치에는 들어가지 않는다.
- **판정을 못 하면 보내지 않는다**: 규칙이 있는 캠페인의 판정 쿼리가 오류면 `NextSubscribers`가 오류를 돌려주고 그 배치는 나가지 않으며 다음 스캔에서 다시 읽는다. 발송 상태, 후속 캠페인 여부, 제외 규칙 여부는 한 조회에서 읽는다. 규칙이 없는 경우 발송 대상을 읽을 때 원장을 조회하지 않는다.
- 배치가 통째로 빠지면 마지막 ID 뒤를 이어 읽는다(빈 결과는 캠페인 종료). 이어 읽기 전에 캠페인이 아직 `running`인지 다시 보고 아니면 `ErrCampaignNotRunning`.
- 후속 캠페인의 전용 경로(`ClaimFollowupBatch`)와 일반 경로는 `NextSubscribers` 안에서 갈라지며 후속 쪽은 바뀌지 않았다. `next-campaigns`가 전체 인원을 다시 셀 때 현재 자격자, 구독자별 기존 제외자, 재개하는 최근 제외 캠페인의 원장상 기존 수신자의 합집합을 세고, 구독자 삭제로 사라진 기존 제외 인원과 수신 인원을 더한다. 같은 사람이 여러 집합에 있으면 한 번만 센다. 이어서 읽을 배치와 확인 창의 남은 인원은 현재 구독자 기준이다. `to_send`는 제외 전 전체 인원이라 끝난 캠페인이 `보낸 수 < 전체`로 보인다 — 캠페인 화면 패널의 「이 발송에서 N명을 뺐습니다」(`GET …/recent-exclude`의 `held`)가 그 차이를 설명한다.

**화면.** 확인 창: 제목·단추는 빼고 난 수(`will_send`), 받는 사람 아래 「합계 N명 · 최근 N일 안에 받은 X명 제외 → M명」, 점검 줄은 안내(i, 경고 아님이라 단추가 「그대로」로 바뀌지 않음), 빼고 0명이면 `recent.all`로 막고(재개는 경고) 다른 점검 줄은 그대로 보인다. 재개는 이미 뺀 수와 체크포인트 뒤에서 새로 제외할 수를 따로 센다. 새로 제외할 수는 현재 발송 자격과 holds를 구독자 ID로 대조해 구한다. 패널: 「켜 두면 발송할 때 이 사람들을 뺍니다…」 한 줄, 「뺀 결과를 리스트로 따로 저장 (선택)」은 구분선 아래 작은 외곽선 단추, 「예상 발송」 옆에 확인 창과 같은 기준 표기, 시작한 캠페인은 「이 발송에서 N명을 뺐습니다」와 잠금 문구(패널의 숫자도 이미 뺀 사람을 세어 재개 대상과 같다). 후속 캠페인은 패널 대신 한 줄. 죽은 키 `campaigns.recent.sendNotice`와 `recent.notApplied`·`clone.receivedWay`는 지웠다.

완료 캠페인의 패널은 저장된 전체 대상(`to_send`)과 완료 시점에 저장한 확정 제외 수를 표시한다. 발송 대상은 전체 대상에서 확정 제외 수를 뺀 값으로, 발송 실패가 있어도 대상에 포함한다. 원장 만료나 수신 구독자 삭제로 계산된 발송 대상이 발송 성공 수보다 작으면 화면은 성공 수를 발송 대상의 최소치로 사용한다. 표 아래에는 캠페인 시작 시각, 반송 주소 집계 안내, 원장 보존 범위로 규칙 기간을 모두 확인할 수 없을 때의 안내를 표시한다. 완료 편집 화면은 `include_coverage=true`로 현재 원장 시작일만 요청하고, 저장된 대상·제외 수는 다시 세지 않는다. 다른 캠페인이 같은 리스트에 발송하거나 이미 제외된 구독자를 발송 중·완료 후에 삭제해도 완료 패널의 확정 제외 수는 유지된다. 미리보기와 제외 리스트 저장은 기존 제외 기록을 포함하고, 이 캠페인이 이미 보낸 구독자는 이후 발송 이력만으로 새로 제외하지 않는다.

**알려진 틈(고치지 않음).** ① 규칙을 켠 두 캠페인(또는 켠 캠페인과 규칙 없는 캠페인)이 같은 사람을 같은 순간에 읽으면 둘 다 나갈 수 있다 — 원장은 발송 뒤에 쓰이므로 「먼저 나간 쪽」이 아직 기록되지 않았다. ② 원장 행이 없는 발송(기록 실패, 강제 종료 직후)과 **원장 기록 시작(2026-11-13) 이전의 발송은 「받은 적 없음」**으로 본다 — 덜 빼는 쪽으로만 틀린다(패널의 기록 시작 안내는 그대로). ③ 규칙은 첫 발송 시작 전에만 바꿀 수 있다. 일시정지 후 재개를 예약해도 시작 시각은 남으므로 잠금이 유지된다.

**원장 보존·삭제와의 관계.** 창은 최대 30일, 보존은 12개월이라 보존 정리(`axm_campaign_sends` 12개월)는 판정에 닿지 않는다. 발송한 캠페인은 12개월 동안 삭제가 막혀(LST-55) 최근 발송이 원장에서 사라지지 않는다(`axmDeleteSent` 문구의 「최근 발송 제외에 쓰이므로」는 이제 사실이다). 구독자를 지우면 그 사람의 원장·holds 행도 함께 사라진다. 「고른 캠페인」의 원본이 모두 지워지면 새로 제외할 사람은 0명이다. 재개할 때도 holds에 남은 사람은 계속 제외한다. holds는 캠페인이나 구독자 삭제 시 함께 지워지며 보존 정리 대상이 아니다. 완료 집계는 구독자 ID 없이 캠페인 규칙에 숫자만 남긴다.

예약 편집 저장은 LST-67의 트랜잭션에서 변경된 리스트와 저장된 최근 제외 규칙으로 발송 가능한 사람이 남는지 확인한다. 최근 수신 기록과 기존 제외 기록 때문에 0명이면 편집을 거절한다. 발송 전 확인 창도 같은 제외 조건으로 남은 인원을 세고 최근 제외로 전원이 빠지면 사유를 표시한다.

**마이그레이션 `v6.2.1-axm.21`**은 제외 기록과 캠페인 참조 테이블(`axm_campaign_recent_holds`, `axm_campaign_recent_hold_lanes`), 판정 함수, 후보 조회·구독자 삭제에 필요한 색인을 추가한다. 캠페인 생성 트리거가 참조 행 세 개를 만든다. 운영 반영 때는 백업 역할이 새 테이블을 읽을 수 있는지 확인한다.

**마이그레이션 `v6.2.1-axm.22`**는 최근 제외 규칙에 완료 제외 수 열을 추가한다. 캠페인이 완료되는 트랜잭션에서 트리거 `axm_recent_holds_finished`가 해당 수를 저장한다. 기존 완료 캠페인은 업그레이드 시 남아 있는 holds를 집계한다. 업그레이드 전에 삭제된 제외 기록은 복구할 수 없다.

**마이그레이션 `v6.2.1-axm.23`**은 구독자별 holds가 삭제될 때 같은 트랜잭션에서 캠페인 규칙에 삭제 인원만 더한다. 완료 트리거는 남은 holds와 삭제 인원을 같은 스냅샷에서 합산한다. 기존 완료 집계는 유지되며, `.23` 적용 전에 완료 집계에 반영되지 않은 삭제는 복구할 수 없다.

**마이그레이션 `v6.2.1-axm.24`**은 재개 대상 집계에서 현재 캠페인의 보존된 발송 원장을 읽는 함수를 추가한다. 완료 패널은 발송 성공 수를 최소치로 사용한다.

**마이그레이션 `v6.2.1-axm.25`**는 구독자 삭제와 함께 원장에서 지워진 수신 인원만 숫자로 보존한다. 보존 기한으로 원장만 삭제된 행은 이 숫자에 포함하지 않는다. 적용 전에 지워진 원장 행은 소급 집계할 수 없다.

**배치 성능(LST-19 자료, PostgreSQL 17.7, 구독자 40만 명·원장 약 1,500만 행).** `axm-recent-hold-batch`가 기존 `(subscriber_id, sent_at)` 색인으로 조회하고 holds에 쓰는 시간을 쟀다. 1,000명씩 서로 다른 위치의 첫 실행 다섯 번에서 전사 30일 53.7–62.6ms, 같은 팀 30일 48.3–52.3ms, 고른 캠페인 20개 30일 47.4–51.9ms, 전사 7일 32.7–35.3ms, 같은 팀 14일 42.3–46.9ms였다. 같은 위치를 다시 읽으면 10.4–16.9ms였다. 30일 세 범위는 승인한 50ms 목표를 넘었다. `campaign_id`가 들어간 보조 색인은 로컬 시험에서도 목표를 충족하지 못했다. 500명 단위로 줄인 별도 실험의 30일 최대값은 각각 38.8·34.1·31.9ms였다. 이 결과로 규칙이 적용되는 캠페인의 배치 상한을 500명으로 바꾸는 계획을 승인받았다. 규칙 없는 배치의 조회는 0.34–3.00ms였다. 확인 창의 40만 명 집계는 30일 규칙이 있으면 3.37–3.86초, 규칙이 없으면 1.73–1.92초였고, 표본 10명은 122–138ms였다. 재현 자료는 `reports/listmonk/65/bench/recheck/`에 있다.

**500명 상한 초기 실험.** 같은 1,500만 행 원장에서 범위별로 서로 겹치지 않는 5구간을 골라 500명씩 두 번 이어서 읽었다. 규칙 조회와 제외 기록 저장을 합친 500명 최대는 전사 31.7ms·같은 팀 30.1ms·고른 캠페인 28.8ms였다. 1,000명 누적 중앙값은 각각 57.3ms·58.1ms·54.5ms였다. 기존 후보 조회까지 합치면 500명 최대는 63.8ms·31.7ms·30.7ms, 1,000명 누적 중앙값은 67.6ms·61.2ms·57.5ms였다. 이 값은 로컬 PostgreSQL 왕복 시간이며 SMTP 발송 시간은 포함하지 않는다. 측정 SQL과 원시 로그는 `reports/listmonk/65/bench/approved-500/`에 있다.

**후보 조회와 제외 저장 개선 후.** PostgreSQL 17.7에서 40만 구독자·원장 15,005,051행으로 500명 두 배치를 읽었다. SQL 결과를 ID 배열로 받은 재실행의 최대 시간은 전사 41.557ms·팀 39.887ms였다. 구독자 행을 실제 Go 모델로 읽은 별도 실행의 최대 시간은 전사 44.039ms·팀 38.851ms였다. 다른 실행의 전사 첫 구간에서 52.967ms와 54.266ms가 관측됐다. 규칙 조회, 후보 조회와 제외 기록 저장을 모두 잰 결과와 실행 계획은 `reports/listmonk/65/bench/1127-bounded-send/`에 있다.

**11월 27일 승인에 사용한 측정.** 같은 데이터에서 매 구간마다 연결 풀을 새로 열고 500명 두 배치를 연속 처리했다. 상태와 규칙 조회, 후보 조회, 제외 저장의 두 배치 합계는 108회 모두 50ms 미만이었다. 첫 전사 구간은 44.625ms였고, 최대는 전사 46.363ms, 팀 48.028ms, 고른 캠페인 48.359ms였다. 후보와 제외 결과는 이전 코드와 일치했다. 상세 측정은 `reports/listmonk/65/bench/1127-first-batch/`에 있다.

## 제외 결과로 새 리스트 만들기 (LST-46)

미리보기 표 아래의 「새 리스트로 만들기」는 표의 「예상 발송」 명단을 새 비공개 리스트로 굳히고, 그 캠페인의 발송 대상을 그 리스트 하나로 바꾼다.
이 기능 자체는 발송 엔진·스키마를 바꾸지 않는다(마이그레이션 없음). **LST-65부터 규칙을 켜 두는 것만으로 발송에서 빠지므로 이 리스트는 선택 사항이다**(결과를 리스트로 굳혀 두고 싶을 때). 화면의 단추는 「뺀 결과를 리스트로 따로 저장 (선택)」이다.

- **API** `POST /api/campaigns/recent-exclude/list`: 요청은 미리보기와 같은 규칙·`list_ids`·`campaign_id`에 `name`(비우면 서버가 이름을 붙임), `team`, `no_team`을 더한다. 응답은 `list`, `counts`(대상·제외·추가), `as_of`, `source_lists`다. 라우트는 `lists:manage_all` 또는 팀원(`listMaker`)이면서 캠페인 관리 권한이 있어야 한다.
- **한 트랜잭션**: REPEATABLE READ에서 대상·제외를 다시 세고, 리스트를 만들고, `axm_recent_exclusion()`이 돌려준 「제외되지 않은 구독자」를 `confirmed`로 넣고, 넣은 행 수가 센 수와 같은지 확인한 뒤에야 커밋한다. 다르면 전부 롤백한다. 대상 계산은 발송 쿼리와 같은 `axm_campaign_audience` 규칙이라 차단·해지·더블 옵트인 미확인·동적 리스트가 미리보기와 같게 처리된다. 겹치는 사람은 한 번만 들어간다.
- **리스트**: 비공개·싱글 옵트인·활성, 태그 `제외-적용-리스트`와 팀 태그, 열 프리셋은 첫 원본 리스트의 것. 기본 이름은 「{첫 리스트} 외 k개 · 최근 N일 제외 · 날짜」이며 같은 이름이 있으면 ` (2)`를 붙인다. 화면은 확인 창에 보여 준 이름을 그대로 보내므로 브라우저와 서버의 날짜가 달라도 저장되는 이름이 보인 이름과 같다(이름을 비우면 서버가 붙이는 이름은 API를 직접 쓸 때만). 이름 중복 확인은 커밋된 리스트를 보고 하므로 리스트 만들기는 DB 자문 잠금(`pg_advisory_lock`, 트랜잭션 밖 별도 연결)으로 한 번에 하나씩 실행한다. 동시에 두 요청이 오면 뒤의 것은 앞의 것이 끝난 뒤 시작한다. 설명에 원본 리스트(이름·ID), 기간, 범위(고른 캠페인이면 ID), 기준 시각, 대상·제외·추가 인원이 남는다. 감사 기록은 `list.create`의 `made_from_recent_exclude`(캠페인, 원본 리스트, 기간, 범위, 인원, 기준 시각)다.
- **팀**: 팀원은 자기 팀으로 고정, 관리자는 원본 리스트의 팀을 따르거나(기본) 팀을 고르거나 「팀 없음」을 고른다(`reactionTeams`를 반응 리스트와 같이 쓴다). 「같은 팀」 범위는 새 리스트에 팀이 있어야 하므로 이 범위에서는 「팀 없음」이 400이고 화면에도 그 선택이 없다.
- **거절**: 만들 수 없는 리스트가 하나라도 섞이면 403(일부만으로 굳힌 명단이 캠페인 전체 대상을 대신하면 안 되므로 미리보기처럼 조용히 거르지 않는다). 예상 발송 0명, 원본 없음, 같은 팀 범위인데 팀 태그 없음, 없는 리스트는 400. `campaign_id`가 있으면 일반 캠페인의 초안·예약 상태만 되고(일시정지·진행 중·끝남은 400) 다른 팀 캠페인은 403이다. `campaign_id`가 0이면 아직 저장 전인 새 캠페인이다.
- **대상 교체는 화면이 한다.** 서버는 캠페인을 건드리지 않는다. 저장된 캠페인은 리스트를 만든 직후(그 사이에 아무것도 기다리지 않고 폼의 대상을 먼저 바꾼 뒤) 화면이 기존 캠페인 저장으로 대상을 바꿔 저장하며 별도 「수정됨」 알림은 띄우지 않는다. 실패하거나 다른 저장이 진행 중이어서 저장되지 않으면 「리스트는 이미 만들어졌습니다. 변경사항을 저장해야 발송 대상이 바뀝니다.」를 보인다(리스트는 남는다). 새 캠페인은 폼에만 반영되어 「만들기」 때 저장되며, 그 전에 떠나면 저장하지 않은 변경 경고가 뜬다. 규칙 스위치는 켠 채로 두며, 그 뒤 규칙을 바꿔 미리보기에 다시 제외되는 사람이 나오면 결과 줄 대신 버튼이 돌아와 새 리스트를 다시 만들 수 있다.

보장하지 않는 것: 고정되는 것은 **만든 시각의 명단**이다. 그 뒤 차단·해지된 사람은 발송 때 빠지고, 누가 그 리스트에 사람을 넣으면 그 사람에게도 나간다(리스트 잠금 없음). 리스트를 만든 뒤에도 규칙을 켜 두면, 발송 시각에 기간·범위에 새로 걸리는 사람을 그 리스트에서 제외한다. 규칙을 끄면 저장한 명단에 그 뒤의 수신 이력을 반영하지 않는다. 만든 때 N명 → 지금 M명 비교는 발송 전 확인 창(LST-48)의 몫이다. 뽑기의 「이미 받음 · 같은 원본」 범위는 굳힌 리스트로 보낸 캠페인을 원본의 발송으로 세지 않는다(범위 「전체」는 센다). 같은 팀 범위는 새 리스트가 팀 태그를 물려받으므로 센다(「팀 없음」으로 만들면 세지 않는다).

### 측정 (로컬 Postgres 17.7, 합성 구독자 40만 명, 일반 캠페인 50개의 발송 기록 120만 행을 30일에 흩음)

단위는 초다. 제외는 미리보기 응답, 추가는 만들기 응답의 값이라 두 호출 사이에 14일 경계를 지나는 행이 있으면 대상 − 제외와 추가가 한 명 어긋날 수 있다(같은 팀 14일 행). 미리보기는 `POST …/preview`, 만들기는 `POST …/list`(리스트·구성원 삽입 포함)의 왕복 시간이다. **측정 중 호스트 부하가 높았다(load average 30~50, 다른 작업과 공유)**. 같은 행 수를 `subscriber_lists`에 넣는 것만으로도 40만 행에 36.8초(트리거 `axm_block_subscription`·`axm_guard_dynamic_subscription`과 외래 키 확인)였다. 만들기 시간의 대부분이 이 삽입이므로 반응 리스트와 같은 비용 구조다.

| 범위·기간 | 대상 | 제외 | 추가 | 미리보기 | 만들기 |
|---|---:|---:|---:|---:|---:|
| 전사 7일 | 396,000 | 213,243 | 182,757 | 5.6 | 42.3 |
| 전사 14일 | 396,000 | 327,566 | 68,434 | 6.4 | 26.1 |
| 전사 30일 | 396,000 | 395,999 | 1 | 6.7 | 9.1 |
| 같은 팀 14일 | 396,000 | 327,560 | 68,441 | 5.1 | 14.3 |
| 고른 캠페인 1개 14일 | 396,000 | 11,007 | 384,993 | 4.1 | 83.2 |

가장 큰 경우(약 38만 명 삽입)는 한 요청이 80초를 넘길 수 있다. 앞단 프록시 시한이 이보다 짧으면 요청이 끊겨도 서버 트랜잭션은 끝까지 가거나 롤백되므로 리스트가 반만 남지는 않는다(끊긴 뒤 리스트가 만들어졌는지는 리스트 목록에서 확인).

### upstream을 따라갈 때

- Go: `cmd/handlers.go`의 라우트 1줄, `cmd/axm_recent_exclude.go`(`checkRecentRequest`로 미리보기와 검증을 공유), `internal/core/axm_recent_exclude.go`의 `MakeRecentExcludeList`, `queries/axm_recent_exclude.sql`의 쿼리 2개, `models/queries.go`.
- 화면: `frontend/src/components/RecentSendExclude.vue`(버튼·확인 창·결과 줄), `frontend/src/views/Campaign.vue`(`onRecentListMade`, `madeList`, `canChangeLists`; JSON 파싱은 upstream의 `parseFormJSON`을 쓴다). 새 i18n 키는 `campaigns.recent.list*`, `campaigns.recent.makeList`, `lists.recentExclude.*`(ko·en).
- 시험: `cmd/axm_recent_list_db_test.go`, `frontend/cypress/e2e/campaign-recent-exclude.cy.js`.

## 예약 시각의 시간대 선택과 지역 시각 병기 (LST-50)

캠페인 설정의 「나중에 발송」 선택기를 **고른 시간대(기본 KST)** 의 시각으로 읽고 보여 준다.
이전에는 선택기가 브라우저 시간대로 `Date`를 만들어, 뉴욕 시간대 컴퓨터에서는 같은 예약이 다른 시각으로 보였다.

- **저장 값은 그대로다.** `send_at`은 순간(ISO, `TIMESTAMPTZ`)이고 서버·발송 엔진·예약 판정은 바뀌지 않았다. 열어서 그냥 저장해도 예약 시각은 움직이지 않는다.
- **고른 시간대는 캠페인 `attribs`의 `axm_send_tz`**(IANA 이름, 예 `America/New_York`)에 보관한다. 새 열·마이그레이션·설정 키가 없다. 키가 없거나 이 브라우저가 모르는 이름이면 KST로 보인다. 예약을 끄고 저장하면 키를 지운다. 캠페인 화면의 attribs 탭 JSON에서는 이 키를 숨기고 저장할 때 합친다. 복제하면 예약된 캠페인의 시간대만 따라온다(attribs의 나머지는 이전처럼 복사하지 않는다).
- 서버는 캠페인 저장 때(`cmd/axm_send_tz.go`, `validateCampaignFields`) `axm_send_tz`가 실제 시간대 이름인지만 확인한다. 틀리면 400이다. `time/tzdata`를 바이너리에 넣어 호스트의 zone 파일에 기대지 않는다. 발송 쪽 코드는 이 키를 읽지 않는다. 템플릿의 `.Campaign.Attribs`에는 보이지만 쓰지 않으면 무해하다. 이전 이미지로 되돌리면 키는 attribs에 남고 무시되며, 이전 이미지의 attribs 탭에는 보인다.
- 선택기 오른쪽 버튼으로 시간대를 고른다: 검색(한국어 이름·도시·영문 IANA 이름·약어), 자주 쓰는 곳(KST·뉴욕·LA·도쿄·런던, 코드 고정), 이 브라우저에서 최근 고른 5곳(`localStorage`), 브라우저가 아는 모든 시간대. 시간대를 바꾸면 **순간은 그대로**이고 입력 칸의 숫자만 그 시간대의 시각으로 바뀐다.
- 입력 칸 아래 줄에는 같은 순간의 KST(고른 시간대가 KST면 생략)와 자주 쓰는 곳의 시각이 월/일 (요일) 시:분으로 붙는다. 컴퓨터의 시계와 고른 시간대의 오프셋이 다르면 노란 안내 줄이 이 컴퓨터 시각을 알려 준다.
- 캠페인 목록의 예약 줄은 그 캠페인의 시간대로 찍고 약어를 붙인다(`09:00 EST`, 저장된 시간대가 없으면 `KST`). 약어는 브라우저가 EST·PST 등으로 주는 곳은 그대로이고, 한국·일본은 KST·JST로 고정하며, 그 밖은 `UTC+13`처럼 적는다. 다른 날짜 열(만든 날 등)은 브라우저 시간 그대로다.
- 변환(`frontend/src/schedule-time.js`)은 서머타임을 `Intl`로 처리한다. 고른 시간대에 없는 시각(시계를 앞으로 돌리는 날의 1시간)을 입력하면 1시간 뒤로 밀리고, 두 번 있는 시각(뒤로 돌리는 날)은 먼저 오는 쪽이다. 화면의 지역 줄과 목록은 항상 저장될 순간으로 계산하므로 보이는 값과 저장 값이 어긋나지 않는다.
- **알려진 한계:** 날짜 선택기는 브라우저 로컬 필드로 동작한다. 컴퓨터가 서머타임이 있는 지역(예: 뉴욕)일 때 **그 컴퓨터의** 존재하지 않는 로컬 시각(3월 둘째 일요일 02:00–02:59)에 걸리는 시각은 1시간 밀려 보일 수 있다. 한국 시간대 컴퓨터에는 없다.
- 한국어 도시 이름은 약 60곳 표(`KO_CITIES`)이고 나머지는 브라우저의 한국어 시간대 이름이나 IANA 이름으로 보인다. 브라우저에 `Intl.supportedValuesOf`가 없으면 자주 쓰는 곳 + UTC만 목록에 나온다.
- 화면의 문구는 `ko`·`en`에만 있다(`campaigns.sendTz.*`). 다른 언어는 기본(en) 문구로 보인다.
- 시험: `frontend/tests/schedule-time.test.mjs`는 `TZ`를 바꿔(`Asia/Seoul`, `America/New_York`, `Pacific/Auckland`, `UTC`) 돌린다(CI가 세 가지를 돌리고 이미지 빌드가 UTC로 돌린다). `cmd/axm_send_tz_test.go`, `frontend/cypress/e2e/schedule-time.cy.js`.

**후속 후보 (이번에 하지 않음): 받는 사람별 현지 시각 발송.** 각 수신자의 시간대에 맞춰 같은 현지 시각(예: 현지 09:00)에 보내는 기능이다. 발송 엔진 변경이 필요하고(업스트림 knadh/listmonk#2374), 수신자 `country` 데이터가 약 41%에만 있어 효과가 제한적이다. 이 변경은 입력·표시만 다룬다.

## 발송 전 주소 검사 (LST-43)

반송될 가능성이 큰 주소를 보내기 전에 보여 주고 사람이 고치게 한다. 발송을 막지 않고, 발송 루프(`internal/manager`)와 공용 `utils.SanitizeEmail`에는 손대지 않았다. 검사는 화면이 요청할 때만 돈다. DB 변경·마이그레이션이 없고 외부 검증 API와 SMTP 접속 검사도 쓰지 않는다.

### 분류

한 주소가 여러 분류에 들 수 있다. 화면의 "위험"은 확정과 경고를 합쳐 중복 없이 센 수다.

| 분류 (코드) | 판정 | 무게 |
|---|---|---|
| 형식 오류 (`format`) | `utils.SanitizeEmail` 실패 | 확정 |
| 도메인·메일 서버 없음 (`dead`) | MX가 없고 A/AAAA도 없음, 또는 도메인이 없음 | 확정 |
| 메일을 받지 않는 도메인 (`nullmx`) | MX가 `.` 하나뿐 (RFC 7505) | 확정 |
| 일회용 주소 (`disposable`) | 내장 목록의 도메인 또는 그 하위 도메인 | 경고 |
| 역할 주소 (`role`) | 로컬파트(`+태그` 제외)가 `info`, `booking`, `support` 등 (`internal/addrcheck/roles.go`) | 경고 |
| 미확인 (`unknown`) | DNS 시간 초과·SERVFAIL 등 | 위험에 넣지 않음 |

- Go 표준 리졸버는 NXDOMAIN과 NODATA를 구분해 주지 않아 "도메인 없음"과 "메일 서버 없음"은 한 분류다.
- MX가 정상이어도 사서함이 실제로 있는지는 모른다.
- 국제화 도메인은 punycode로 바꿔 조회한다.
- 주소 리터럴(`qa@[192.0.2.17]`, RFC 5321 §4.1.3)은 DNS를 거치지 않고 그 호스트로 가므로 조회하지 않고 미확인으로 둔다(위험에 넣지 않고 가져오기에서 빼지 않는다).

### DNS 조회 (`internal/addrcheck/dns.go`)

- Go 리졸버(`PreferGo`)로 MX를 묻고, 없다는 답이면 주소 레코드를 묻는다. 이름 끝에 점을 붙여 호스트 `resolv.conf`의 search 도메인을 타지 않는다.
- 조회 1건 제한 3초, 동시 8개, 같은 도메인은 요청이 겹쳐도 한 번만 조회한다. 대기 중인 도메인은 20,000개까지다.
- 캐시는 프로세스 메모리에 도메인 단위로 둔다: 정상 7일, 확정 위험 1일, 미확인은 캐시하지 않는다. 최대 50,000개이고 넘으면 오래된 것부터 버린다. 재시작하면 비워진다.
- 한 요청이 DNS를 기다리는 시간은 8초다. 그 안에 안 끝난 도메인은 `pending`으로 답하고 조회는 뒤에서 계속한다. 화면은 3초마다 최대 10번 다시 묻고, 그래도 남으면 미확인으로 보인다.

### API (읽기 전용, 감사 기록 없음)

- `POST /api/subscribers/address-check` (`subscribers:import`): 본문 `{emails: [...]}` 최대 50,000개. 분류별 건수와 요청 순서 기준 `issues: {index: [분류...]}`를 준다. 주소는 저장하지 않고 답에도 다시 싣지 않는다.
- `POST /api/lists/address-check`: 본문 `{list_ids: [...]}`. 볼 수 있는 리스트만 남겨 `axm_campaign_audience`(차단·해지 제외, 이중 동의는 확인된 사람, 동적 리스트 포함)의 주소를 검사한다. 다른 리스트 API처럼 라우트 권한 대신 리스트별 권한으로 거른다. `subscribers:get_all` 또는 `subscribers:get`이 있을 때만 분류별 예시 20개와 구독자 ID·주소(분류당 5,000명까지, 넘으면 `truncated`)를 준다. 동적 리스트가 섞이면 그 미리보기와 같은 규칙을 따른다: 바탕 리스트를 볼 수 있어야 하고, 바탕이 전체 구독자면 `subscribers:get_all`이 있어야 한다. 하나라도 어기면 답 전체가 건수만이다. 주소마다 그 주소의 모든 분류(`tags`)와, 관리할 수 있는 일반 리스트(`targets`)에 자기 구독이 있는지(`direct`)를 같이 준다. 뽑기로 이어져 구독 해지가 함께 번지는 다른 리스트(`axm_propagate_draw_unsub`)는 `linked`(이름)와 `linked_hidden`(볼 수 없는 리스트 수)으로 알려 준다. 대상이 500,000명을 넘으면 검사하지 않고 `too_large`로 답한다. `checked_lists`는 검사한 리스트 수, `unchecked_lists`는 요청했지만 볼 수 없어 뺀 리스트 수다. 본문에 `optin: true`를 주면 옵트인 캠페인의 대상, 곧 발송기(`next-campaign-subscribers`·`-dynamic`, 종류 `optin`)와 같이 고른 이중 동의 일반 리스트의 미확인 구독자(차단 제외)를 검사한다. 동적 리스트는 옵트인 메일을 보내지 않는다.

### 화면

- **무엇을 보는지의 표시(LST-69)**: 캠페인·가져오기 끝의 패널은 형식·도메인(DNS)·일회용·역할 주소만 본다(`cmd/axm_address_check.go`가 제공자 규칙·오타 도메인을 지우고, 차단·반송 이력은 가져오기 검사만 쓴다). 그래서 0건이면 「위험 주소가 없습니다」가 아니라 「형식·도메인 검사에 걸린 주소 없음」이라 쓰고(`addressCheck.clean`), 결과가 나온 뒤에는 접은 상태에서도 항상 범위 줄 `addressCheck.limits`(`data-cy=address-limits`)가 오타 도메인·반송 이력·차단·사서함 존재를 보지 않는다고 말한다. 검사를 마치면 0건이어도 「자세히」에서 다시 검사할 수 있다. 가져오기 끝 상자는 이중 동의 리스트에서 확인된 구독만 발송 대상으로 센다고 안내한다(`addressCheck.listScopeOptin`). 일회성 가져오기 옵션과 관계없이 현재 구독 상태를 리스트별로 집계하는 규칙이다.
- **캠페인 편집**: 리스트 선택 바로 아래에 한 줄 요약(`AddressCheck.vue`). 일반 캠페인과 옵트인 캠페인(위 `optin` 대상) 모두에 보인다. 펼치면 분류별 건수·예시·목록 보기·구독 해지. 구독 해지는 기존 `PUT /api/subscribers/lists`(`unsubscribe`)를 써서 권한 검사와 감사 기록(`subscriber.lists_unsubscribe`)이 그대로 적용되고, 고른 리스트 가운데 사용자가 관리할 수 있는 일반 리스트(응답의 `targets`)에서만 한다. 모두 확인 대화를 거치고, 대화와 패널은 뽑기로 이어져 함께 해지되는 리스트를 밝힌다. 동적 리스트나 읽기 전용 리스트로만 들어온 사람(`direct`가 아님)은 해지 대상에서 빠지고 버튼도 그 수만큼만 센다. 차단 버튼은 없다(이 포크의 차단은 주소 해시 억제라 되돌리기 어렵다).
- **가져오기 열 맞춤 검토**: 가져올 주소를 검사해 분류별 건수와 원본 행 번호를 보인다. 확정 위험 주소(형식 오류·도메인/메일 서버 없음·메일을 받지 않는 도메인)는 **스위치 없이 항상 뺀다**(고정 줄 `import.addr.fixedRules`, `data-cy=map-address-fixed`). 스위치는 「역할 주소도 빼기」(`basic` 강도에서는 「역할·일회용 주소도 빼기」, 기본 끔) 하나뿐이다. 새 파일을 고를 때마다(같은 탭에서 앞 가져오기를 끝낸 뒤 포함) 스위치는 기본값으로 돌아간다. 뺀 행은 업로드 CSV와 요약 수에서 빠지고, 「빠진 행 CSV 내려받기」(행 번호·주소·이유)는 브라우저에서만 만든다. 검사가 답할 때까지(조회가 남아 다시 묻는 동안 포함) 올리기 버튼은 잠기고, 검사가 실패하면 그대로 올릴 수 있다. 이메일 열을 바꾸면 다시 검사한다. 차단 모드와 원본 그대로 모드(raw·ZIP)에는 이 검사가 없다.
- **가져오기 끝 상자**: 가져오기 상태 응답(`GET /api/import/subscribers`)이 그 가져오기가 구독시킨 리스트(`axm_lists`, 권한으로 거른 뒤, 차단 모드는 없음)를 같이 준다. 끝나면 그 리스트를 같은 패널로 검사한다. 상태와 리스트는 한 잠금 안에서 같이 읽어, 다음 가져오기가 겹쳐도 한 작업의 건수와 다른 작업의 리스트가 섞이지 않는다. 묻는 사람이 볼 수 있는 리스트만 주므로, 볼 수 없는 사람의 화면에는 검사가 없다. 볼 수 없는 리스트 수는 `axm_lists_hidden`으로 준다. 리스트 검사 응답의 `checked_lists`가 0이면(볼 수 있는 리스트가 없음) 패널은 "위험 없음" 대신 검사하지 않았다고 알린다. 이번 파일이 아니라 리스트 전체 기준이다.
- **일부 리스트만 볼 수 있을 때** (캠페인·가져오기 끝 공통): 숫자는 검사한 리스트의 대상뿐이므로 "발송 대상" 대신 "검사한 대상"이라고 쓰고, 볼 수 없는 리스트 N개는 검사하지 않아 위험 주소가 더 있을 수 있다고 따로 한 줄로 알린다. 이때 위험이 0이어도 초록(위험 없음) 상태로 보이지 않는다(캠페인은 `unchecked_lists`, 가져오기 끝은 그에 더해 `axm_lists_hidden`).

### 일회용 도메인 목록

`internal/addrcheck/disposable_domains.txt`는 [disposable-email-domains](https://github.com/disposable-email-domains/disposable-email-domains)의 `disposable_email_blocklist.conf`를 커밋 `f4cad16eb9fa2cd9ceb352ff5a8c213a25a10083`(2026-11-18, 10,400개)에 고정해 그대로 넣은 것이다. 라이선스는 CC0 1.0 Universal(퍼블릭 도메인 기증, 그 저장소의 `LICENSE.txt`)이라 AGPL 배포와 함께 쓸 수 있다. 갱신하려면 새 커밋의 파일로 바꾸고 파일 머리와 이 절의 커밋을 고친다.

### 운영에서 알 것

- 컨테이너에서 외부 도메인의 MX 조회가 막혀 있으면 전부 "미확인"으로 보인다. 오류로 막히지는 않는다.
- 미확인 도메인은 캐시하지 않으므로, 응답 없는 도메인이 섞인 리스트는 검사할 때마다 3초쯤 걸린다.
- DB 변경이 없어 이전 이미지로 그대로 되돌릴 수 있다. 되돌리면 화면과 API만 사라진다.

### 검증

`go test ./internal/addrcheck/`, `cmd/axm_address_check_db_test.go`(일반·동적·이중 동의·차단 제외·권한·주소 숨김·`too_large`·pending, DNS는 가짜), `frontend/tests/csv-import.test.mjs`, `frontend/cypress/e2e/address-check.cy.js`(두 검사 API는 고정 응답, 구독 해지와 가져오기는 실제 서버).

## 발신자 주소 목록 (LST-49)

캠페인의 발신자 주소(From)는 자유 입력이라 운영에 앞 공백(#56)과 자리표시자 `change-me@…`(초안 #35–40)가 저장됐다(LST-37). 설정에 팀이 쓰는 주소 목록을 두고, 캠페인에서는 그 목록에서 고르게 하며, 서버가 저장할 때 막는다.

- **설정 `axm.from_addresses`** (`[]`): 항목은 `이름 <주소>` 또는 `주소`. 저장할 때 앞뒤 공백 제거, 주소 부분 소문자, 같은 항목 중복 제거. 따옴표가 필요한 로컬 파트(`"two words"@…`)는 따옴표를 유지한다. 형식 오류·줄바꿈(앞뒤 포함)·자리표시자(`change-me@`, `example.com`·`.org`·`.net`, `.example`·`.invalid`·`.test`, 설정 목록은 설치 기본값 `*.yoursite.com`도)는 400. 최대 50개. 설정 화면의 발신 구역 맨 위에서 편집한다. 바꾸면 서버가 다시 시작된다.
- **빈 목록 = 기능 꺼짐.** 캠페인 화면은 이전처럼 입력 칸이다. 이때도 서버는 From의 앞뒤 공백을 지우고 `change-me` 계열·예시 도메인 주소를 400으로 막는다(설치 기본 `noreply@listmonk.yoursite.com`은 막지 않는다. 새 설치·CI가 깨진다). 운영에 `aegislab_us@…`를 넣는 일은 반영 때 사람이 설정 화면에서 한다.
- **목록이 있으면** 캠페인 만들기·고치기·시험 발송이 목록 밖 From을 400(`campaigns.fromNotAllowed`)으로 막는다. 값이 비면 `app.from_email`(목록에 있을 때) 또는 목록 첫 항목이 들어간다. 주소만 같은 값(공백·대소문자·표시 이름 차이)은 목록의 표기로 바뀌어 저장된다. 일시정지 캠페인은 From을 바꾸지 않으면 검사하지 않는다(발송 중인 것을 막지 않는다).
- **시작·예약도 막는다.** 초안을 running·scheduled로 바꿀 때 저장된 From이 목록에 없으면(목록이 비었으면 자리표시자이면) 400. 목록과 주소만 같은 From(공백·표시 이름 차이)은 목록의 표기로 바꿔 시작한다. 목록 줄의 「시작」은 캠페인을 열지 않고 보내므로 이 검사가 없으면 `change-me@` 초안이 나간다. 이미 예약된 캠페인과 재개는 건드리지 않는다.
- **From을 보내지 않았을 때**: 목록이 비어 있으면 기본값(`app.from_email`)도 같은 검사를 지난다(자리표시자면 400, 앞뒤 공백은 지움, 줄바꿈이 있으면 400). 목록이 있으면 기본값이 아니라 목록이 정한다(기본값이 목록에 있으면 그것, 아니면 첫 항목). 직접 보낸 값은 앞뒤 줄바꿈도 400이다.
- **사용자 지정 `From` 헤더**는 목록을 쓰는 동안 400(`campaigns.fromHeaderNotAllowed`) — 보낼 때 헤더가 검사한 From을 덮어쓰기 때문이다. 일시정지 캠페인은 저장된 헤더를 그대로 둘 때만 통과하고(저장 전 값과 비교), 헤더를 넣거나 바꾸면 400이다. 복제는 From 헤더를 빼고 보낸다. 시작·예약 때도 같이 본다.
- **기존 값은 고치지 않는다.** DB 일괄 수정 없음. 목록 밖 From의 초안을 열면 경고(`data-cy=from-warning`)가 뜨고 선택 칸이 비어 있다. 열기만 해서는 바뀌지 않고, 목록에서 골라 저장해야 한다. 완료·발송 중 캠페인은 저장된 값을 읽기 전용으로 보인다.
- **복제**는 서버가 일치시킨 목록 항목(없으면 원본 From 그대로)을 보내고, 목록 밖 From이면 서버가 400으로 알린다(고른 뒤 복제). **옵트인 캠페인**은 `from_email`을 보내지 않아 같은 기본값을 쓴다.
- **계정 발신자(LST-8, `axm.sender_domains`)와의 관계:** 그 기능이 켜지면 From은 로그인 계정이 정하므로 이 목록은 쓰이지 않는다(설정 값은 남는다) 이 모드에서는 자리표시자 검사도 하지 않는다(기존 동작 유지). 트랜잭션 메일 API와 시스템 알림 메일의 From은 범위 밖이다.
- 규칙의 순수 함수는 `cmd/senders.go`의 `placeholderFrom`·`matchFromAddress`·`normalizeFromAddresses`다. 나중의 발송 전 확인 창이 `placeholderFrom`을 다시 쓸 수 있다. 주소 해석은 서버 한 곳이다: 캠페인 응답(`from_match`: 목록의 몇 번째 항목과 일치하는지 또는 null, `from_placeholder`)과 `/api/config`(`from_default`: 새 캠페인이 시작하는 항목)가 답을 주고, 화면은 그 값만 써서 선택·경고를 정한다(주소를 직접 해석하지 않는다). 복제는 서버가 일치시킨 항목, 없으면 원본 From을 그대로 보내 서버가 판단한다(목록 밖 From의 초안은 복제가 400). 특이 표기(공백·주석·이스케이프·꺾쇠)는 `TestFromStateOddNotations`와 Cypress `from-addresses.cy.js`가 묶음으로 확인한다.

마이그레이션 `v6.2.1-axm.15`는 설정 행 하나를 넣을 뿐이고 새 테이블·시퀀스는 없다. 이전 이미지로 되돌리면 행은 남고 이전 이미지는 읽지 않는다(From 검사만 사라진다).

업스트림 v7로 옮길 때: v7은 From을 여러 개 두고 자동완성하는 자유 입력이다. 그 입력을 이 목록에 맞춰 제한하는 화면 연결과 서버 검사를 다시 붙인다. 운영 반영 때는 목록에 실제 쓰는 주소를 먼저 넣고, `app.from_email`(기본 `aegislab_korea@`)을 팀이 쓰는 주소로 바꿀지 정한다. 목록 밖 기존 초안은 열 때 경고가 뜬다.

## 캠페인 삭제 제한 (LST-55)

2026-11-23 00:43 캠페인 #60 이 발송 도중 멈추고 삭제됐다. 발송 중 캠페인을 지우면 이미 큐에 든 메일은 나가는데 발송 기록(`axm_campaign_sends`)은 남지 않고(`axm-record-campaign-sends` 가 `JOIN campaigns`), 삭제는 발송 기록을 CASCADE 로 함께 지워 「최근 발송 제외」·반응 집계가 그 수신자를 못 본다. 그래서 서버가 삭제를 거절한다. 스키마·마이그레이션 변경은 없다.

### 거절되는 캠페인
단건(`DELETE /api/campaigns/:id`)·일괄(`DELETE /api/campaigns?id=…` 또는 검색·`all`) 모두 HTTP 409. 다음 중 하나라도 맞으면:

- 상태가 `running` 또는 `paused` — 먼저 취소해야 한다.
- `axm_campaign_sends` 에 이 캠페인의 행이 있다.
- `sent > 0` 이고 시작(없으면 생성) 시각이 12개월(`core.SendRetentionMonths`) 안이다 — 발송 기록이 아직 쓰이는 중일 수 있다(취소 직후 몇 초).

발송 기록 보존 기간이 지나 기록이 정리되면 그 캠페인은 다시 지울 수 있다. 한 번도 보내지 않은 캠페인(임시 저장, 시작 전 예약, 시험 발송만 한 것)은 지금처럼 지워진다. 일괄 삭제는 하나라도 걸리면 아무것도 지우지 않고, 걸린 수와 앞 3개의 이름을 알려 준다.

### 구현
- `queries/axm_audit.sql` 의 `axm-delete-campaigns-guarded` 한 문장이 대상 행을 `FOR UPDATE` 로 잡고, 걸린 행이 없을 때만 같은 문장에서 `DELETE` 한다. 대상 조건은 upstream 의 `delete-campaigns` 와 같다. 확인과 삭제가 한 문장이라 그 사이에 상태가 바뀌지 않는다. upstream 의 `Core.DeleteCampaign(s)` 와 `queries/campaigns.sql` 은 그대로 두었고 이 포크는 쓰지 않는다.
- `internal/core/axm_audit.go` 의 `DeleteCampaignsGuarded` → `cmd/campaigns.go` 의 `DeleteCampaign`·`DeleteCampaigns`. 거절 문구는 i18n `campaigns.axmDeleteSending`·`axmDeleteSent`·`axmDeleteBlockedMany`.
- 화면(`frontend/src/views/Campaigns.vue`): 행의 휴지통이 running·paused 이면 흐리게(`delete-blocked`) 두고 호버·포커스 툴팁(`campaigns.axmDeleteSendingHint`)으로 이유를 보인다. 클릭 동작은 없다. 그 밖에는 지금의 확인 창이고, 서버가 409 를 주면 그 문구를 안내 창으로 보인다(`api` 의 `disableToast`, 일괄 삭제 포함). 다른 오류는 토스트.

### 삭제 감사 행
`campaign.delete` 행이 삭제 시점의 값을 남긴다. `count` = 보낸 수, `detail` = `{status, sent, to_send}`(감사 화면에는 상태·보낸 수·보낼 대상 수로 보인다). 값은 삭제 문장이 돌려준 것이라 삭제 시점의 값이다. 감사 행 쓰기는 삭제와 별도 문장이라 실패하면 로그만 남는다(이전과 같다). 거절된 시도는 감사에 남기지 않는다.

### 알려진 한계
- 발송한 캠페인(취소한 실수 발송 포함)은 12개월 동안 목록에 남는다. 숨김·보관 표시는 만들지 않았다.
- 발송 시작 직후 `sent` 가 아직 0 이고 기록도 쓰이기 전에 취소하고 바로 지우면 통과한다(몇 초). 발송기의 진행 상태는 삭제 조건에 넣지 않았다.
- 이전 이미지(`axm.7` 이하)로 되돌리면 제한이 사라진다(마이그레이션이 없다).

### upstream 을 따라갈 때
upstream 이 `DeleteCampaign(s)` 핸들러를 바꾸면 `cmd/campaigns.go` 의 두 핸들러가 충돌한다. 새 핸들러가 `DeleteCampaignsGuarded` 를 부르는 구조를 지킨다.

### 검증
`cmd/axm_campaign_delete_db_test.go`(DB 시험: 거절·허용·일괄·권한 밖·감사 값), `frontend/cypress/e2e/campaign-delete-guard.cy.js`.

## 구독자 추가 전 주소 규칙 (LST-53)

운영 반송 조사(2026-11-21)에서 발송 직전에 붙인 스크래핑 주소가 92~94% 반송됐고, 형식부터 틀린 주소(오타 도메인 `gmail.con`·`gmaii.com`·`gmal.com`·`gmail.co`, Gmail에 없는 로컬파트 `-`·`_`·6자 미만)는 전부 hard였다. 그래서 구독자가 들어오는 길에서 서버가 주소를 거절한다. 세 단계로 나눠 넣는다: **1단계(이 절의 구현)** 문법·제공자 규칙·오타 도메인, **2단계(LST-56, 아래 절)** DNS(MX/A)·차단 목록·hard 반송 이력·강도 스위치(구독자별 검증 상태 표는 쓰는 곳이 3단계뿐이라 3단계로 미뤘다), **3단계** 이미 있는 구독자 일괄 검증·발송 전 경고·리스트 만들기 경로. 계획 전문은 태스크 LST-53의 plan.md.

### 1단계 규칙 (`internal/addrcheck/rules.go`, `typo_domains.json`) — DB·네트워크 없음

- **제공자 규칙 (`provider`)**: 대상은 `gmail.com`·`googlemail.com`뿐(Google Workspace 도메인에는 적용하지 않는다). `+태그`를 뗀 로컬파트가 `a-z 0-9 .` 밖의 글자를 가지거나, 점으로 시작·끝나거나 점이 연속이거나, 6자 미만(점 포함)이거나 30자 초과(점 제외)이면 거절한다. 근거는 Google 도움말 "Create a username"(https://support.google.com/mail/answer/9211434): 영문·숫자·마침표만, 6~30자, 마침표 연속·처음·끝 불가. **도움말은 마침표가 길이에 들어가는지 말하지 않으므로**(2026-11-21 aside 확인) 잘못 거절하지 않는 쪽으로, 점을 넣어도 6 미만이거나 점을 빼도 30 초과일 때만 거절한다. 2004년 이전의 짧은 Gmail 주소가 있을 수 있어 6자 미만 거절은 오탐 가능성이 작게 남는다. 네이버·야후·아웃룩 규칙은 근거를 확인하지 못해 넣지 않았다(후보).
- **오타 도메인 (`typo`)**: 두 경로가 있다. ① `typo_domains.json`의 `domains` 표(26개: `gmail`·`hotmail`·`outlook`·`yahoo`·`naver`·`icloud`의 알려진 오타)에 **정확히 일치**할 때. 표에는 `gmail.co`·`gmail.cm`·`gmail.om`·`naver.co`처럼 **실제로 있는 최상위 도메인도 들어 있다**(운영 반송 조사에서 전부 hard였던 주소라서 표가 알고 있는 것만 거절한다). ② 어떤 도메인이든 마지막 라벨이 `tld.labels`(`con cmo comm coom ocm vom xom`, 실재하지 않는 라벨)이면 거절하고 `.com`으로 고친 주소를 제안한다. 편집 거리 추측은 하지 않는다(표에 없는 도메인을 규칙이 모르는 채 오판하지 않으려고). 오타 주소를 자동으로 고쳐 넣지는 않는다: 고친 주소가 남의 사서함일 수 있어 사람이 확인한다.
- 규칙을 바꾸면 `RulesVersion`(`rules.go`)을 올린다(3단계에서 저장할 검증 상태가 옛 규칙의 것인지 가린다). 같은 JSON을 BASIS 크롤러가 읽을 수 있다(아래).
- `s.com` 같은 가짜 도메인은 이 규칙이 아니라 2단계의 DNS(메일 서버 없음)로 걸린다.

### 걸리는 길 (`cmd/axm_address_rules.go`)

| 길 | 동작 |
|---|---|
| 관리자·API 단건 추가 `POST /api/subscribers` | 400, 메시지에 사유와 제안 주소. 헤더 `X-Axm-Address-Rule`(`provider`·`typo`)과 `X-Axm-Suggest`(제안 주소, 퍼센트 인코딩: ASCII 밖의 바이트·제어 문자·`%`만 `%XX`로 바꾼다. `decodeURIComponent`로 읽는다. 폼은 제안의 도메인만 가져와 입력한 이름 앞부분은 그대로 둔다) |
| 주소 수정 `PUT`·`PATCH /api/subscribers/:id` | **주소가 바뀔 때만** 검사. 이름 등 다른 항목만 고치는 저장은 막지 않는다(옛 주소가 규칙에 걸려도 편집 가능) |
| 공개 구독 폼 | 400(규칙에 걸린 주소는 사람이 고칠 수 있게 이유를 알린다) |
| 대량 가져오기 (구독 모드) | 그 행을 넣지 않고 사유별로 센다. 차단 모드는 형식과 LST-103의 `local`·`tld`만(무엇이든 차단할 수 있어야 하되 주소일 수 없는 값은 아니다) |

`Importer.SanitizeEmail`은 그대로다(`cmd/bounce.go`·`cmd/tx.go`·캠페인 From 검사가 같이 쓴다). `POST /api/subscribers/address-check`의 응답 분류에도 `provider`·`typo`가 들어간다.

### 가져오기 결과

- 가져오기 상태(`GET /api/import/subscribers`)에 `axm_rejected`(사유별: `format` `domain` `provider` `typo`, 열 맞춤이 뺀 행의 `dead` `nullmx` 포함)와 `axm_rejected_total`, 열 맞춤이 업로드 전에 뺀 행 수 `axm_excluded`, 이 가져오기의 번호 `axm_import_id`. 사유 `domain`은 설정의 도메인 허용·차단 목록에 걸린 행이다. `total`은 파일을 다 읽은 뒤 파일의 레코드 수가 된다(셀 안 줄바꿈은 한 레코드, 빈 줄은 세지 않고 칸 수가 맞지 않는 행은 센다. 읽는 동안에는 줄 수로 어림한 값). 열 맞춤 업로드는 사람이 고른 파일의 레코드 수(`axm_file_rows`)를 쓰므로, 같은 파일을 원본으로 올린 것과 같다.
- 열 맞춤 업로드는 요청 매개변수에 `axm_excluded`(뺀 행: 원본 행 번호·주소·사유·제안), `axm_source_rows`(변환된 행마다의 원본 행 번호), `axm_file_rows`(고른 파일의 레코드 수, 헤더 제외)를 함께 보낸다. 서버는 뺀 행을 거절 행과 함께 세고, 서버가 거절한 행도 원본 행 번호로 적는다. 행 번호는 스프레드시트 기준(헤더 = 1, 빈 줄도 센다, 셀 안 줄바꿈은 한 행)이다.
- `GET /api/import/subscribers/rejected?id=<axm_import_id>`(`subscribers:import`): 그 가져오기의 거절된 행을 CSV(행 번호·이메일·사유·제안 주소, UTF-8 BOM)로 준다. `id`는 필수이고 가져오기 상태의 `axm_import_id`를 쓴다. 번호가 없거나 마지막 가져오기의 번호가 아니면(다음 가져오기가 시작됐거나 앱이 다시 켜졌으면) 410, 가져오기를 시작한 사용자가 아니고 `subscribers:get_all`도 없으면 403. 서버는 마지막 가져오기의 거절 행을 최대 50,000개 메모리에 두고 다음 가져오기가 시작되면 버린다. 건수는 전체를 센다. 값이 `=+-@`로 시작하면 앞에 `'`를 붙여 스프레드시트가 수식으로 읽지 않게 한다.
- 감사 기록 `import.finish`의 detail에 `rejected`(사유별 건수)가 들어간다. 거절된 주소는 쓰지 않는다.
- 이미 있는 구독자의 행도 규칙에 걸리면 적용하지 않는다(새 리스트에 붙지 않는다).

### 외부 유료 검증 서비스 — 넣지 않고 후보만

ZeroBounce, NeverBounce, Kickbox, Bouncer, Emailable, Mailgun Validate, AWS SES 계열(사서함 존재까지 확인). 가격·약관은 확인하지 않았다 — 도입을 검토할 때 조사한다. SMTP RCPT 확인은 하지 않는다(발송 IP 평판을 깎고 Gmail 등은 거짓 응답을 준다).

### BASIS 크롤러(`creator_emails`)에도 같은 규칙을 두는 것을 권한다 (구현은 별도)

스크래핑 주소가 반송의 원천이므로 listmonk에서 거절되기 전에 추출 단계에서 걸러야 수집량 지표가 맞는다. 방법은 둘이다. (가) BASIS가 `POST /api/subscribers/address-check`를 호출한다 — 규칙이 한 곳이지만 API 사용자와 네트워크가 필요하다. (나) `internal/addrcheck/typo_domains.json`과 Gmail 규칙(위 문단)을 BASIS가 같이 읽는다 — 이 JSON이 (나)를 위해 `go:embed` 파일로 분리돼 있다. LST-103의 `local`·`tld`도 같다: 로컬부분 규칙(위 「로컬부분 기호·없는 TLD」)과 `iana_tlds.txt`를 읽으면 된다.

### 운영에서 알 것

- DB 변경이 없어 이전 이미지로 그대로 되돌릴 수 있다. 되돌리면 거절이 사라진다.
- 강도 스위치는 2단계에서 넣었다(아래 「주소 검증 2단계 (LST-56)」: 환경 변수 `LISTMONK_app__axm_address_gate`).

### 검증

`go test ./internal/addrcheck/`(운영에서 본 틀린 주소 꼴 포함), `cmd/axm_address_rules_db_test.go`(단건·수정·PATCH·가져오기 사유별 건수·거절 CSV·차단 모드).

## 주소 검증 2단계 (LST-56)

1단계(LST-53)는 주소 하나만 보고 판정했다. 2단계는 **DB가 아는 것**(예전에 차단됨, 반송 이력), **일회용 목록**, **DNS**(없는 도메인·메일을 받지 않는 도메인)를 같은 관문(`cmd/axm_address_gate.go`, 표는 `internal/addrcheck/gate.go`의 `Gate`)에서 판정한다. 단건 추가·주소 수정·공개 폼·대량 가져오기가 같은 표를 쓴다. 3단계(기존 리스트 일괄 검사·발송 전 경고)는 넣지 않았다(아래).

### 판정 표

한 주소에 여럿이 걸리면 위에서부터 첫째가 사유다. 거절 = 400(가져오기는 그 행을 넣지 않음). 3a·3b(LST-103)는 아래 별도 절.

| 순서 | 코드 | 뜻 | 동작 |
|---|---|---|---|
| 1~3 | `format` `provider` `typo` | 1단계 규칙 | 거절 |
| 3a | `local` | 로컬부분(`@` 앞)에 글자·숫자가 없거나 기호로 시작하거나 끝남 (LST-103) | 거절. 주소만 보는 규칙이라 DB·DNS 앞 |
| 3b | `tld` | 도메인의 마지막 라벨이 IANA 최상위 도메인 목록에 없음 (LST-103) | 거절. 끌 수 없다 |
| 4 | `suppressed` | 차단된 주소(`axm_suppressed_emails`) | 거절. 전에는 조용히 차단 상태로 들어갔다 |
| 5 | `bounced` | hard 반송·수신 거부 신고 이력(`axm_bounced_emails`) | 거절 |
| 6 | `disposable` | 일회용 도메인(내장 목록에 도메인 자체가 있을 때만: 정확 일치) | 거절 |
| 7 | `nullmx` | 메일을 받지 않는다고 밝힌 도메인(`MX 0 .`) | 거절 |
| 8 | `dead` | 도메인 없음·메일 서버 없음 | 거절 |
| – | `role` | 역할 주소(info@ 등) | **넣고 경고** |
| – | `unknown` | DNS 시간 초과·일시 오류·예산 초과·주소 리터럴 | **넣고 「확인 못 함」 경고**. 거절하지 않는다 |

DB(4·5)를 DNS(7·8)보다 먼저 본다: 차단·반송이면 DNS를 기다리지 않는다. 일회용을 거절, 역할을 경고로 둔 것은 사람이 승인했다(2026-11-23). 일회용 거절은 목록의 도메인과 **정확히 일치**할 때만이다(`addrcheck.ListedDisposable`). 목록 도메인의 하위 도메인(`x.mailinator.com`)은 캠페인·리스트 패널에서는 지금처럼 일회용 경고로 분류되지만 관문은 거절하지 않고, 열 맞춤 검토도 그 행을 빼지 않는다(`basic`이면 1단계대로 경고). 바꾸려면 `Gate`의 줄과 열 맞춤 스위치 문구만 바뀐다.

- **차단 모드 가져오기와 `status: blocklisted` 단건 추가·수정은 4~8(차단·반송·일회용·DNS)을 보지 않는다**(무엇이든 차단할 수 있어야 한다). 1~3은 둘이 다르다: **차단 모드 CSV는 형식과 설정의 도메인 허용·차단 목록(`privacy.domain_*`), 그리고 LST-103의 `local`·`tld`만** 본다(없는 TLD `gmail.con`과 기호 로컬 `-abc@`는 거절하고, `gmail.co` 같은 실재 TLD의 오타와 6자 미만 Gmail 이름은 들어간다), **`blocklisted` 단건 추가·수정은 1~3 전부**(오타·Gmail 규칙은 400)를 본다.
- **공개 구독 폼은 4·5를 보지 않는다**(차단·반송 여부를 밖에서 알아낼 수 없게). 차단된 주소는 지금처럼 트리거가 차단 상태로 넣는다. 1~3·6~8은 본다.
- 주소 수정은 **주소가 바뀔 때만** 본다. 같으면 DB도 DNS도 조회하지 않는다.
- 이미 있는 구독자의 행도 걸리면 새 리스트에 붙지 않는다(hard 반송 이력이 있는 기존 구독자 포함).
- 자동 교정·자동 삭제는 하지 않는다. 「그래도 추가」 우회 버튼은 없다.

### 강도 스위치

환경 변수 `LISTMONK_app__axm_address_gate` 또는 설정 파일의 `[app] axm_address_gate`(둘 다 koanf 키 `app.axm_address_gate`. 설정 화면의 DB 설정은 아니다. 앱을 다시 켜야 적용):

- `full`(기본. 값이 없거나 모르는 값도 같다): 표 전부.
- `nodns`: DNS(7·8·`unknown`)만 뺀다. CI(`axm-image.yml`)와 `scripts/axm/axm`이 앱을 이 값으로 띄운다(시험 환경에는 DNS가 없다). 시험 범위는 줄이지 않았다.
- `basic`: 1단계와 같다(1~3만). 운영에서 문제가 생겼을 때 이미지 롤백 없이 되돌리는 길이다.

### API

- 거절 400의 헤더 `X-Axm-Address-Rule`에 새 코드(`suppressed bounced disposable nullmx dead`, LST-103의 `local tld`)도 실린다. 메시지는 i18n `subscribers.addr.<코드>`.
- 통과했지만 경고가 있으면 200 응답에 헤더 `X-Axm-Address-Warn: role|unknown`. 본문은 바뀌지 않는다(API 호환).
- `POST /api/subscribers/address-check`(열 맞춤 검토): 응답 `issues`에 `suppressed`·`bounced`가 더해진다(강도가 `basic`이면 없음). 응답의 `gate`(`full`·`nodns`·`basic`)는 서버의 강도다: `nodns`·`basic`이면 이 API도 DNS를 조회하지 않고(가져오기와 같은 결과가 되도록), `basic`이면 열 맞춤이 일회용을 거절 대상이 아닌 경고로 다룬다(서버가 거절하지 않으므로 원본 CSV와 같은 행이 들어간다). `Summary`의 숫자는 바뀌지 않는다(캠페인·리스트 패널이 같이 쓴다). **이 API로 `subscribers:import` 권한자가 다른 팀이 차단한 주소를 포함해 차단·반송 여부를 보게 된다.** 가져오기 결과 상자에서 어차피 보이는 정보라 승인된 범위다(2026-11-23).
- 가져오기 상태에 `axm_warned`(사유별 `role` `unknown`)와 `axm_warned_total`. 경고 행은 들어가고 건수만 센다. 거절 CSV에는 넣지 않는다(「넣지 않은 행」의 뜻을 지킨다). 감사 기록 `import.finish` detail에 `warned`. 사유 코드는 위 표와 같다(`axm_rejected`에 `suppressed` `bounced` `disposable`이 더해진다).
- 가져오기는 구독 모드에서 행을 500개씩 묶어 판정한다(DB 질의 1번 + DNS 대기 묶음당 최대 10초). 로그에는 사유 코드만 쓰고 주소를 쓰지 않는다(속성 JSON 오류 로그에도 주소를 쓰지 않는다). 경고 건수는 그 행이 DB에 커밋된 뒤에 센다(롤백된 행은 세지 않는다). 거절 CSV는 형식 오류 행과 관문이 거절한 행이 섞여도 파일 순서다.

### DNS (`internal/addrcheck/dns.go`)

1단계(LST-43)의 조회기를 쓰되 세 가지를 바꿨다. MX가 없으면 A와 AAAA를 **따로** 묻는다(`LookupIP`의 `ip4`·`ip6`): 둘 다 「그런 기록 없음」일 때만 `dead`이고, 한쪽이 일시 오류면 `unknown`이다(Go 리졸버의 `LookupIPAddr`는 한쪽이 없고 한쪽이 SERVFAIL이어도 「없음」이라 답해 멀쩡한 도메인이 죽은 것으로 보였다). **확인 못 함(`unknown`)도 60초 캐시**(`UnknownTTL`)해서 응답 없는 도메인을 묶음마다 3초씩 다시 기다리지 않는다. **새 조회는 초당 50건까지만 시작**(`MaxPerSecond`, 모든 요청 합산. 동시 8개 상한은 그대로)해 큰 가져오기가 호스트의 리졸버를 몰아치지 않게 한다. 컨테이너의 리졸버가 초당 50건을 못 받아 주면 이 옵션을 낮춘다. 상한은 최근 50번의 시작 시각을 기억해 지키므로 프로세스가 잠시 멈췄다 풀려도 어느 1초에도 50건을 넘지 않는다. 측정(가짜 리졸버: 정상 20ms, 도메인의 5%는 3초 무응답): 5만 행·도메인 2천 종이 45초, 가장 긴 묶음 10초, 동시 8개·초당 51건 이하, 확인 못 함 2,757행. 측정 시험은 `go test -run '^TestGateImportTiming$' ./cmd`로만 돈다.

### 로컬부분 기호·없는 TLD (LST-103)

운영 가져오기에서 `-@a6.nyc`·`++@brunaa.secrett`·`-abc@icloud.com`처럼 로컬부분이 기호뿐이거나 기호로 시작하는 값, 실재하지 않는 TLD가 유효한 주소로 들어왔다(`net/mail`은 이를 받는다). 두 규칙을 더했다. 둘 다 주소만 보므로 `typo` 다음, DB·DNS 앞(판정 순서 `format provider typo local tld suppressed bounced disposable nullmx dead`)이고, **끌 수 있는 설정이 없다**. 거절 사유 코드는 `local`·`tld`다: 가져오기 결과(`axm_rejected`)·거절 CSV 사유 칸·감사 `import.finish`의 `rejected`·400의 `X-Axm-Address-Rule`·`POST /api/subscribers/address-check`의 `issues`에 나온다.

- **`local`** (`addrcheck.localIssue`): `+태그`를 떼지 않은 로컬부분 전체를 글자(유니코드 L)·숫자(N)·결합 표지(M)로 본다. **첫 글자가 글자·숫자**여야 하고 **끝이 글자·숫자**여야 한다. 끝의 결합 표지(M)는 앞 글자에 붙는 것으로 보고 건너뛴다: 데바나가리 `नमस्ते`는 통과하고, 기호에 표지가 붙은 `abc-` + U+0301은 기호로 끝나므로 걸린다. 그러니 글자·숫자가 하나도 없는 값, `- + . _`뿐 아니라 `・`(U+30FB)·이모지 같은 비ASCII 기호로 시작하거나 끝나는 값도 걸린다. `kim+news@`·`john_smith@`·`o'brien@`·`a@`·`1@`·`홍길동@`는 통과한다. Gmail 규칙(`provider`)이 먼저 걸리는 주소는 `provider`로만 센다.
- **`tld`** (`addrcheck.knownTLD`): `asciiDomain`(punycode·소문자)의 마지막 라벨이 `internal/addrcheck/iana_tlds.txt`에 없으면 거절한다. 점 없는 도메인(`kim@localhost`, `kim@con`)은 그 라벨이 TLD다. **예약 이름(`test` `example` `invalid` `localhost` `local` `internal`)도 거절한다**: 우회 설정은 없다. 주소 리터럴(`[192.0.2.1]`)은 TLD를 보지 않는다. 오타 도메인(`typo`)에 걸리는 주소는 `typo`로만 센다(`gmail.con`은 `typo`).
- 로컬부분이 틀린 주소의 오타 도메인은 제안하지 않는다(`-abc@gmail.con`을 `-abc@gmail.com`으로 고치라 해도 다시 거절되므로 `local`로 알린다).
- **모든 길에 같은 규칙**: 가져오기(CSV·API, 구독 모드·차단 모드), 관리자·API 단건 추가·수정(`status: blocklisted`도, 주소가 바뀔 때만), 공개 구독 폼, `basic`·`nodns`·`full` 모두. 차단 모드는 `addrcheck.SyntaxIssue`로 `local`·`tld`만 본다. 차단 가져오기는 도메인 라벨 검사(`format`)를 하지 않으므로 `SyntaxIssue`는 도메인 라벨이 틀린 주소(`-abc@-mx.secrett`, `kim@foo_bar.secrett`)도 로컬·TLD 규칙으로 판정한다(라벨만 틀리고 TLD는 실재하는 `kim@-host.com`은 전과 같다).
- **보이지 않는 문자 정리를 세 길이 같이 한다**: 가져오기·단건 추가·수정·공개 폼이 판정·저장 전에 같은 함수 `utils.StripInvisible`(U+FEFF, U+200B–U+200D, U+2060 제거)을 쓴다. 열 맞춤 화면(`frontend/src/lib/csv-import.js` `cleanEmail`)이 지우는 집합과 같다. 한 길에서만 바뀐 주소가 다른 구독자와 맞아 막히거나 덮어쓰이는 일이 없다. `Importer.SanitizeEmail`(반송·트랜잭션 메일 공용)은 바꾸지 않았다.
- **열 맞춤 화면도 서버와 같게**: `validEmail`이 점 없는 도메인을 서버 판정에 맡긴다(`kim@localhost` → `tld`). 열 맞춤이 `duplicate`로 빼는 반복 주소는 첫 행이 사유로 빠졌으면 같은 사유로 함께 센다(원본 업로드가 행마다 세는 것과 같다). 구독 모드는 화면이 `axm_excluded`로 보내고, 서버가 거절하는 첫 행(차단 모드의 `local`·`tld` 포함)의 반복 행은 업로드 요청의 `axm_repeats`(행 번호·주소·첫 행 번호 `of`)로 보내 서버가 첫 행과 같은 사유로 센다(`Session.reject`; 사유는 서버가 정하고 요청에서 읽지 않는다). 점검 API가 `local`·`tld`를 `issues`에 낸다.
- **패널은 그대로**: 캠페인·리스트 주소 검사 패널(`CheckListAddresses`)은 `Provider`·`Typo`처럼 `Local`·`TLD`도 지우고 센다 — 확정·위험 숫자는 DNS·일회용·역할 판정만으로 전과 같다. 열 맞춤 검토(`CheckImportAddresses`)는 새 분류를 낸다.
- **기존 구독자는 건드리지 않는다**(정리는 별도 일). 주소를 바꾸지 않는 수정(이름·속성)은 관문도 보이지 않는 문자 정리도 거치지 않는다: 화면이 저장된 주소를 그대로 보내는 PUT과 이름만 담은 PATCH는 주소를 그대로 둔다(저장된 주소에 제로폭 공백이 있어도 지워지지 않는다). 저장된 주소와 다른 주소가 올 때만 정리하고 관문을 거친다. 이미 있는 구독자의 행이 가져오기에서 걸리면 새 리스트에 붙지 않는다.
- **테스트 주소**: 예약 TLD도 거절하므로 관문을 지나는 시험 주소는 실재 TLD를 쓴다. 규칙은 `<도메인>.example.net`(`ok.test` → `ok.test.example.net`; `example.net`은 RFC 2606 예약 2단계 도메인이고 `net`은 IANA에 있다). 한 파일에서는 관문 입력·SQL·단언·가짜 DNS 키를 같이 바꾼다. 자리표시 판정 시험(`senders_test.go`, `axm_preflight*_test.go`, `axm_test_send*_test.go`, Cypress `sender-addresses`·`from-addresses`·`campaign-test-send`)은 `.test`·`.invalid` 자체를 비교하므로 관문 주소만 바꿨다.
- **롤백**: DB 변경이 없다. 이전 이미지로 되돌리면 거절이 사라진다. `LISTMONK_app__axm_address_gate=basic`으로는 꺼지지 않는다(`basic`도 이 두 규칙을 본다).
- **오탐**: `john_@`·`kim-@`처럼 기호로 끝나는 실제 사서함이 드물게 있을 수 있다(요구대로 거절).
- 시험: `internal/addrcheck/tld_test.go`·`gate_test.go`, `cmd/axm_address_symbols_db_test.go`(모든 길·강도·가져오기 두 모드·보이지 않는 문자 세 길·패널 불변), `TestImportFinishAuditHasNewReasons`, `address-gate.cy.js`.

#### 재검토 수정 (2건 critical, 2건 major)
1. **[critical] 이름만 수정하면 제로폭 공백이 지워짐**: `UpdateSubscriber`(PUT)·`PatchSubscriber`는 보낸 주소가 저장된 주소와 같으면(대소문자·공백 무시) 정리·관문을 건너뛰고 저장값을 그대로 둔다. 다른 주소일 때만 `StripInvisible`로 정리한다. 시험 `TestGateNameOnlyEditKeepsTheStoredAddress`.
2. **[critical] 차단 모드가 라벨이 틀린 도메인의 기호·가짜 TLD 주소를 저장함**: `SyntaxIssue`가 `Classify`의 `Format`에서 먼저 빈 값을 돌려주던 것을 `SanitizeEmail` 뒤 로컬·TLD 판정으로 바꿨다(`-abc@-mx.secrett`=local, `kim@-host.secrett`·`kim@foo_bar.secrett`=tld). 시험 `TestUnknownTLD`, `TestGateBlocklistImportSyntaxAndRepeats`.
3. **[major] 차단 모드 열 맞춤에서 반복된 local·tld 행 누락**: 위 `axm_repeats`. Cypress `address-gate`에 차단 모드 raw·mapping 쌍 시험(행 [2,3,5,6,7]·local 3·tld 2 동일).
4. **[major] 기호 뒤 결합 문자가 local을 통과함**: `localIssue`가 끝의 결합 표지를 건너뛴 마지막 글자로 판정한다. 시험 `TestLocalPartSymbols`(`abc-` + U+0301 등).

### 목록의 출처와 갱신 방법

- `internal/addrcheck/iana_tlds.txt` (LST-103): IANA 루트 영역 최상위 도메인(https://data.iana.org/TLD/tlds-alpha-by-domain.txt), 버전 2026120300(2026-12-03 07:07 UTC 갱신, 1,435개)·2026-12-04에 받음. 머리말에 출처·버전·받은 파일의 sha256. 갱신: 같은 주소의 새 파일로 줄을 바꾸고 머리말의 버전·날짜를 고친 뒤 `rules.go`의 `RulesVersion`을 올리고 `scripts/axm/axm check`. 새 TLD는 갱신 전까지 거절된다(자동 갱신 없음).
- `internal/addrcheck/disposable_domains.txt`: disposable-email-domains(CC0)의 커밋 `f4cad16e`(2026-11-18)에 고정. 갱신: 새 커밋의 파일로 바꾸고 파일 머리말과 「일회용 도메인 목록」 절의 커밋을 고친다. 이번에 새 커밋으로 올리지 않았다.
- `internal/addrcheck/role_locals.txt`(전에는 `roles.go`의 코드): 역할 사서함 이름. 출처는 RFC 2142의 사서함 이름과 이 포크가 손으로 더한 흔한 창구 이름이다(외부 목록이 아님). 갱신: 줄을 더하거나 빼고 `go test ./internal/addrcheck/`. 내용은 전과 같다.
- 두 파일 머리말에 `Source`·`To update`(와 `Commit`·`License` 또는 `Updated`)가 있어야 하고 항목이 1개 이상이어야 한다(`gate_test.go`).

### 반송 이력 표 (`axm_bounced_emails`, 마이그레이션 `v6.2.1-axm.16`)

- 주소의 sha256 해시(`axm_email_hash`)만 저장한다(`axm_suppressed_emails`와 같은 방식). 행: `email_hash`, `kind`(`hard`·`complaint`), `bounce_id`(그 반송 기록), `subscriber_id`(그 반송의 구독자), `created_at`. **반송 기록 한 건에 한 행**이고, 같은 주소에 구독자 둘의 반송이 있거나 한 구독자의 서로 다른 주소가 반송돼도 행은 따로다.
- **넣기**: `core.RecordBounce`가 한 트랜잭션에서 그 반송이 가리키는 주소를 설정 `axm.bounce_email`에 적고(`axm-bounce-address`) `record-bounce`를 실행한다. `bounces`의 INSERT 트리거 `axm_bounced_record`가 hard·complaint 행이 실제로 들어가면 그 주소의 해시를 넣는다. 반송 본문 기록이 실패하면 해시도 없다. soft 반송은 기록하지 않는다. hard 1회면 거절한다(승인된 범위. listmonk는 5xx를 모두 hard로 적어 스팸 차단성 거절도 섞일 수 있다).
- **반송 기록이 안 생기는 반송**(이미 차단된 구독자, 또는 반송 처리 설정의 횟수를 넘은 반송: `record-bounce`가 INSERT를 건너뛴다)도 그 주소를 `bounce_id` 없이 `subscriber_id`와 함께 남긴다(`axm-bounced-unless-recorded`). 같은 구독자에게 같은 해시가 이미 있으면 남기지 않는다(같은 신고가 두 번 와도 행이 하나). **차단된 구독자 자신의 현재 주소는 남기지 않는다**: 차단 표(`axm_suppressed_emails`)가 그 주소를 막고(구독자를 지워도 남는다) 차단 해제 때 풀어 준다. 손으로 차단한 구독자가 받은 신고는 반송 기록이 없어 구독자 화면의 반송 탭이 비활성이라, 여기 행을 남기면 화면에서 풀 길이 없기 때문이다. 그래서 횟수 상한에 이른 구독자가 주소를 바꾼 뒤 새 주소가 반송돼도 새 주소가 남는다.
- **구독자를 못 찾는 반송**(`email`만 오고 그 주소를 가진 구독자가 없음: 주소를 고친 뒤 도착한 SES·Postmark 반송)은 요청의 `email`을 `bounce_id` 없이 남긴다. 지금 그 주소를 가진 구독자가 있으면 그 `subscriber_id`를 단다.
- **어느 주소인가**: 반송 요청이 `email`을 주면 그 주소(메일을 보낸 뒤 주소를 고친 구독자의 반송은 옛 주소를 막고 새 주소는 막지 않는다). `email` 없이 UUID만 오면(내장 POP 수집기, 가입 확인·트랜잭션 메일의 반송) SQL 함수 `axm_mailed_email`이 정한다: 구독자의 현재 주소이되 **주소가 한 번도 바뀌지 않았거나, 반송이 가리킨 캠페인의 발송 기록(`axm_campaign_sends`)이 주소가 바뀐 때보다 1시간 넘게 뒤일 때만**이다. 캠페인이 없는 반송(가입 확인 메일)이나 발송 기록이 보존 기간(12개월)으로 지워진 반송은 주소가 바뀐 구독자라면 남기지 않는다(반송 기록은 그대로 남는다). 1시간은 주소가 바뀌는 순간 진행 중이던 발송(옛 주소를 읽어 둔 묶음)의 여유다.
- **SES 웹훅**(`internal/bounce/webhooks/ses.go` `sesRecipients`)은 알림이 적은 수신자마다 반송 하나를 낸다. 업스트림은 알림 하나에 메일의 첫 수신자 하나만, 알림의 유형으로 적어, 여러 수신자에게 간 메일이 일부만 반송되면 정상 수신자가 영구 거절되고 실제 반송 주소는 다시 들어왔다. 반송: SES가 반송으로 적은 수신자마다 자기 유형으로 — Permanent 안에서도 지연된 수신자(`action` delayed 또는 4.x.x 상태)는 soft, Transient의 5.4.4(없는 도메인)는 업스트림처럼 hard. 적힌 수신자가 없으면 업스트림처럼 첫 수신자. 신고: SES가 신고자로 적은 수신자가 하나면 그 주소, **여럿이면 아무도 기록하지 않는다**(ISP가 신고자를 가리면 SES는 신고했을 수 있는 수신자를 모두 적는다: AWS 문서 complainedRecipients). 적힌 신고자가 없으면 메일 수신자가 하나일 때만 그 주소.
- **주소가 바뀐 때**는 새 표 `axm_email_changes`(`subscriber_id`, `changed_at`)에 있다. `subscribers`의 UPDATE 트리거 `axm_email_changed`가 이메일이 실제로 바뀔 때만 적는다(이름·속성·상태 수정은 적지 않는다). 마이그레이션 전의 수정은 주소를 바꿨는지 알 수 없어 `updated_at > created_at`인 구독자의 `updated_at`을 바뀐 때로 넣는다.
- **가져오기와 DB 연결**: 가져오기의 쓰는 쪽은 업스트림처럼 한 트랜잭션에 여러 행을 넣는다. 관문은 묶음(500행)마다 DB(`axm-address-facts`)를 읽으므로, 묶음을 판정하기 전에 쓰는 쪽에 지금까지의 행을 커밋하라고 알린다(큐의 표시 행). 쓰는 쪽은 다음 행이 올 때 새 트랜잭션을 연다. 그래서 DB 최대 연결이 하나(`db.max_open = 1`)여도 가져오기가 자기 트랜잭션을 기다리며 멈추지 않고, 다른 관리 요청도 묶음 사이에 연결을 얻는다. 커밋은 1만 행이 아니라 500행 묶음마다 일어난다.
- 해시 저장 실패는 반송 기록을 잃게 하지 않는다: 트리거가 오류를 경고로만 남기고(`RAISE WARNING`), 이름 붙이기·보충 INSERT는 savepoint 안에서 한다. 실패한 트랜잭션은 구독자를 못 찾는 반송의 보충 INSERT 전에 연결을 돌려준다(연결이 하나뿐인 설정에서도 막히지 않게).
- **풀기**: 사람이 반송 기록을 지우면(`DeleteBounces`·`DeleteSubscriberBounces`·팀 범위 판) 트리거 `axm_bounced_release`가, 구독자가 **아직 있을 때** 그 반송 기록의 행(`bounce_id`)을 지우고, 그 구독자의 hard·complaint 기록이 하나도 안 남으면 그 구독자의 `bounce_id` 없는 행도 지운다. 구독자 화면의 「반송 기록 삭제」(`DeleteSubscriberBounces`)는 기록이 하나도 없던 구독자(손으로 차단한 뒤 받은 신고)의 `bounce_id` 없는 행도 지운다. 구독자를 지우면서 연쇄로 지워지는 반송 행은 구독자가 이미 없어 해시가 남는다(시험: `cmd/axm_address_gate_db_test.go`). 같은 주소의 다른 반송 기록이 남아 있으면 풀리지 않는다.
- **마이그레이션은 지금 있는 hard·complaint 반송 기록을 넣는다.** 주소는 출처(`source`)별로 그 웹훅이 받는 주소를 담는 필드에서 읽는다(SQL): Postmark `Email`, ForwardEmail `recipient`, Lettermint·Azure `data.recipient`. 읽지 못하면(POP 수집기, 모르는 출처) 위의 `axm_mailed_email` 규칙을 쓴다. 이 행들은 그 반송 기록에 묶여, 기록을 지우면 풀린다.
  - **SES·SendGrid는 알림에 적힌 주소 그 자체로 넣는다**(이강주 결정 2026-11-24). 마이그레이션의 Go 코드(`axm16Notifications`)가 SES·SendGrid 기록의 알림(`meta`)을 읽어, 하드 반송·신고로 적힌 수신자 주소마다 정규화(소문자·앞뒤 공백 제거)한 해시를 **반송 기록에도 구독자에도 묶지 않은 행**(`bounce_id`·`subscriber_id` 없음, 주소마다 한 행)으로 넣는다. 반송 기록·구독자·이름·주소 변경·묶음 순서·재전달·그 뒤의 삭제는 따지지 않는다: 기록 삭제·재등록·주소 변경·재전달·순서 뒤바뀜 때문에 주소가 다른 사람의 기록에 묶이는 일이 생기지 않는다. 반송 기록을 새로 만들지 않는다. 500행씩 읽고 쓴다(연결 하나에서도 돈다). SendGrid 묶음은 한 번만 읽는다.
    - SES: 반송된 수신자마다 자기 상태로 유형을 정한다(웹훅과 같은 규칙: Permanent 안의 지연 `action` delayed·4.x.x는 soft, Transient의 5.4.4는 hard). 신고는 신고자로 적힌 수신자가 하나일 때 그 주소. 수신자가 적혀 있지 않으면 메일 수신자가 하나일 때만 그 주소.
    - SendGrid: 묶음의 `bounce` 이벤트 가운데 soft가 아닌 것의 `email`은 hard로, `spamreport` 이벤트(수신자의 스팸 신고)의 `email`은 complaint로 넣는다. soft는 `bounce_classification`이 technical·content이거나 `type`이 `blocked`(일시 차단)인 것이다. 웹훅도 업그레이드 뒤 `blocked`를 soft로 기록한다(업스트림은 hard로 기록해 영구 거절됐다). 웹훅이 `spamreport`를 기록하지 않는 것은 업스트림 그대로다.
    - SES에서 한 주소가 대소문자만 달리 두 번 적혀 있으면, 그중 하나라도 hard면 hard다(웹훅도 같다).
    - 주소로 인정하는 것은 `@`가 하나이고, 그 앞뒤가 비지 않았으며, 공백이 없는 것이다(앱이 받는 주소 리터럴 `local@[2001:db8::1]`과 점 없는 도메인 `local@internal`도 주소다). 그 밖(`@`만 있는 값 등)은 판단 못 한 건수로 센다.
    - SES가 신고자·반송 수신자를 적었으면 그것만 본다: 신고자가 여럿이면(읽을 수 없는 값 포함) 아무도 넣지 않고, 적힌 반송 수신자가 하나도 읽히지 않으면 메일의 다른 수신자로 대신하지 않는다(둘 다 판단 못 한 건수).
    - **판단 못 하는 항목은 넣지 않고 건수만 남긴다**: 읽을 수 없는 알림, 신고 후보가 여럿인 신고(ISP가 신고자를 가림), 여러 수신자에게 간 메일인데 수신자가 적히지 않은 반송, 주소가 비었거나 주소가 아닌 수신자·이벤트. 기존 기록이 soft여도 센다. 마이그레이션 로그에 「bounced addresses from earlier SES and SendGrid notifications: N kept, M not judged (not kept)」가 남는다.
    - **운영 결과(2026-11-24, `v6.2.0-axm.9` 교체)**: 운영의 기존 SES 반송 698건(hard 498·complaint 2·soft 198)은 `meta`가 `{"sns_message_id": …}` 또는 `{"ses_message_id": …, "sns_message_id": …}`뿐이라 알림 본문·수신자 주소가 없다. 마이그레이션 로그는 「0 kept, 698 not judged (not kept)」였고 `axm_bounced_emails`는 0행이다. 이 주소들은 이관되지 않았고 반송 이력 거절은 교체 뒤 들어오는 반송부터 쌓인다. 주소를 아는 길은 `bounces.subscriber_id`로 이어지는 구독자뿐이며, 그 백필은 따로 정한다.
    - **풀기**: 이 행은 반송 기록을 지워도 풀리지 않는다. 사람이 반송 표의 행을 지운다(아래 SQL 한 줄). 관리자가 업그레이드 전에 반송 기록을 지워 풀어 준 주소도 알림에 남아 있으면 다시 거절되므로 같은 방법으로 푼다.
- **`subscriber_id`도 `bounce_id`도 없는 행과 지워진 구독자의 주소는 푸는 화면이 없다.** 운영에서 풀려면(운영 SQL 쓰기는 사람 몫): `DELETE FROM axm_bounced_emails WHERE email_hash = axm_email_hash('주소');`
- **이관한 SES·SendGrid 주소를 풀 때, 업그레이드 전에 풀어 준 주소가 다시 거절될 때**(관리자가 반송 기록을 지운 주소 등): 운영 DB에서 사람이 `DELETE FROM axm_bounced_emails WHERE email_hash = axm_email_hash('옛주소@example.com');` 한 줄을 실행한다. 주소의 대소문자·앞뒤 공백은 함수가 정리한다. 그 주소의 모든 반송 이력 행이 지워진다. 차단 표는 건드리지 않는다.
- 새 표 `axm_bounced_emails`·`axm_email_changes`와 `subscribers`의 새 트리거는 이전 이미지가 읽거나 기대하지 않으므로 이미지 롤백에 안전하다(롤백한 이미지에서도 트리거는 이메일이 바뀔 때 한 행을 적을 뿐이다). 릴리스 때 백업 역할이 두 표를 읽는지 확인한다(기본 권한이 이미 있어 GRANT는 필요 없을 것이다).

### 화면

가져오기 결과 상자의 거절 사유 줄(차단·반송·일회용·메일을 받지 않는 도메인·없는 도메인이 더해짐)과 「넣었지만 확인이 필요합니다」 상자, 열 맞춤 검토(차단·반송·일회용이 「확정」으로, 「경고」는 역할 주소만, 숫자는 화면이 `issues`로 직접 센다, 스위치 「역할 주소 N행도 빼기」), 구독자 추가·수정 창(새 거절 사유는 이메일 칸 아래에 문장으로, 경고는 저장 뒤 노란 토스트). 시안은 사람이 승인했다(2026-11-23). 캠페인·리스트 주소 검사 패널은 바뀌지 않았다. 단건 저장은 DNS 때문에 최대 4초 걸릴 수 있다(기존 로딩 표시를 쓴다).

### 운영에서 알 것

- 단건 저장·가져오기가 DNS를 기다린다: 단건 4초, 공개 폼 3초, 가져오기 묶음당 10초. 시간 안에 끝나지 않으면 「확인 못 함」 경고로 들어간다(거절하지 않는다).
- 컨테이너에서 DNS가 막혀 있으면 `full`에서도 DNS 사유(없는 도메인·null MX)로는 아무 것도 거절되지 않는다. 새 도메인은 모두 「확인 못 함」으로 들어간다. 거절되는 범위는 `nodns`와 같지만 경고는 다르다. `full`은 그 주소마다 경고를 단다: 단건·수정은 `X-Axm-Address-Warn: unknown`, 가져오기는 결과 상자의 「넣었지만 확인이 필요합니다」 집계(`axm_warned.unknown`)다. `nodns`는 DNS를 보지 않으므로 이 경고가 없다(역할 주소 경고만 남는다). 열 맞춤 검토도 `nodns`·`basic`에서는 「DNS 조회 안 함(서버 설정)」·「주소 규칙만 검사(서버 설정)」로 표시하고, 위험 주소가 없을 때 DNS(와 `basic`이면 차단·반송 이력)를 확인하지 않았다고 적는다.
- hard 반송으로 거절된 주소가 잘못 분류된 것이면 그 구독자의 반송 기록을 지운다(구독자가 있는 경우). 지워진 구독자는 위 SQL.
- 마이그레이션 `.16`은 새 표·트리거만 더한다. 이전 이미지로 되돌려도 동작에는 영향이 없다.

### 3단계 범위 (넣지 않았다)

기존 리스트 일괄 검사(`POST /api/lists/address-check`가 `provider typo bounced suppressed`를 내고 리스트 편집 창에서 문제 주소 목록·구독 해지), 구독자별 검증 상태 표(`axm_address_state`: 주소 해시·상태·사유·규칙 판·검사 시각)와 「검증 안 됨」의 정의, 캠페인 발송 전 확인 창(`cmd/axm_preflight.go`)에 「문제 주소 N명」·「검증 안 된 N명」 경고(발송은 막지 않는다), 리스트 만들기 경로(반응 리스트 후보·최근 발송 제외 리스트)에서 반송·검증 실패 주소 빼기. 화면이 바뀌므로 별도 시안 승인이 필요하다.

### 검증

`go test ./internal/addrcheck/`(`Gate` 표·속도 상한·unknown 캐시·목록 머리말), `cmd/axm_address_gate_db_test.go`(길별 거절·경고·헤더, 반송 기록·풀기·구독자 삭제 뒤 유지, 강도, 가져오기 사유별 건수와 CSV, 마이그레이션 두 번), `internal/subimporter/axm_reject_test.go`(묶음 경계 499·500·501·1203행, 행 번호), `frontend/tests/csv-import.test.mjs`, `frontend/cypress/e2e/address-gate.cy.js`(실제 서버: 일회용·차단 거절, 역할 경고 토스트, 가져오기 결과 상자, 열 맞춤 검토의 새 분류. DNS와 반송 이력은 Go 시험).

## 통계 대시보드 (LST-64)

첫 화면(`/`)이 「발송 결과」다: ① 팀별 비교 → ② 최근 보낸 캠페인(한 줄 표) → ③ 다음 발송 참고 카드 → ④ 현황(접힘, 옛 대시보드 건수 `data-cy` 유지) → 접힌 「지표 정의」. 완료·진행 중 캠페인 화면과 분석 화면 머리에 같은 「결과 요약」(`CampaignResultSummary.vue`)이 붙는다. 30일 열람·클릭 차트 두 개는 뺐다. DB 마이그레이션은 없다(읽기 전용 쿼리).

③의 카드는 리스트(출처)·새 주소 대 기존 주소·요일·제목 길이·국가·최근 발송 겹침·후속 메일 효과다. 팀 표의 캠페인별 클릭률 막대는 비율에 넣는 캠페인 중 최근 12개만 그린다(그 안에서는 오래된 순, 마지막 막대만 파랑). 12개를 넘을 때만 「최근 12/N」을 적는다(LST-85). 영어 머리글은 말을 줄이지 않고 단어 중간에서 끊지 않은 채 칸 안에서 접고, 한국어 머리글도 글자 중간에서 끊지 않는다(띄어쓰기에서만 접힌다). 물음표는 접힌 글 밖에 둔다. 요일·제목 길이 카드에서 확정된 캠페인은 없고 발송 후 3일이 안 된 완료 캠페인만 있으면 「집계 중 · 캠페인 N건 · 발송 N통」이고, 그 줄은 비율·작은 표본·가장 높음에 넣지 않는다. 진행·일시정지·취소만 있거나 캠페인이 없으면 「발송 없음」이다. ③ 카드의 이름 칸은 그 카드에서 가장 긴 이름만큼이다(최소 110px, 반 칸은 최대 16em, 한 줄을 다 쓰는 카드는 최대 22em). 말줄임은 없고, 칸에 마우스를 올리면 이름 전체가 나온다. 최근 발송 겹침 줄은 캠페인 번호와 이름 전체, 그 아래 발송 시각을 보인다. 전체를 보고 있을 때만 팀 이름표(내 팀은 「내 팀」)를 붙이고, 팀을 고른 화면에서는 이름표를 뺀다. 「시각 (KST 6시간 띠)」 카드는 LST-82에서 없앴다: 수신자의 절반은 국가가 비어 있고 미국은 시간대를 알 수 없어, 캠페인 시작 시각의 KST 띠로는 수신자가 받은 현지 시각을 비교할 수 없다. 카드 수가 홀수면 마지막 카드가 한 줄을 다 쓴다(1100px 이하는 한 열). 서버가 합친 「기타」 묶음은 인원과 상관없이 카드 목록에 넣지 않고 「수신자 30명 미만인 묶음은 합쳐서 목록에서 뺐습니다 (N명)」 줄로 적는다. 「표본이 작아 뺀 묶음 N개」에는 세지 않는다.

### 공개 범위 (A안)

`GET /api/stats/campaigns`·`/api/stats/recipients`는 `campaigns:get_analytics` 권한으로 열린다. 응답은 모든 팀의 **결과**다: 캠페인 번호·이름·제목·시작·발송·열람자·클릭자·반송 종류별 건수·팀 태그. 캠페인 읽기 권한이 있고 받는 리스트가 모두 자기 리스트 범위에 있으면 `own=true`다. `lists:manage_all`·Super Admin의 리스트 범위는 전사다. `own=true`인 줄에만 리스트 번호·이름·출처·생성일과 권한에 따른 분석·복제·후속 메일 동작이 붙는다. 다른 팀·혼합 캠페인은 결과와 리스트 개수(`lists_n`)가 나온다. 일반 캠페인 API는 사용자 역할에 따른 읽기 권한을 적용한다. 국가와 주소 나이 모두 전사와 각 팀 범위에서 고유 수신자를 세어 30명 미만인 분류를 서버에서 「기타」(`__other__`)로 합친다. 「팀 없음」의 수신자 묶음도 같은 기준을 쓴다. 공개 표본과 반송률은 묶음 전체 발송 기록으로, 열람률과 클릭률은 추적된 발송 기록으로 계산한다. 카드에는 추적 발송 수와 고유 수신자 수가 함께 보인다. 추적 수신자가 200명 미만이면 반응률 대신 추적 표본 상태를 표시한다.

### 숫자 정의

- 열람자·클릭자는 분석 API와 같다(구독자 번호가 빈 열람·클릭 행은 한 사람). 시험이 같은 식으로 맞춘다.
- 비율 분모는 발송. **집계가 끝나고(발송 후 3일) 추적이 켜진 완료 캠페인**만 열람·클릭 비율에 들어가고, 반송·신고는 추적과 무관하게 집계가 끝난 완료 캠페인만이다. 진행 중·집계 중·추적 없음은 줄에는 보이되 비율·중앙값·직전 대비에서 빠진다(발송 수 합계에는 완료 캠페인이 다 들어간다). `추적 없음`은 증빙 v1과 같이 추적 설정이 꺼졌거나 발송 후 전체 기간의 열람·클릭 기록이 모두 0건일 때 표시한다. 열람 기록이 있고 클릭만 0이면 클릭률은 0%다.
- 반송률 = hard+soft 행 ÷ 발송, 신고율 = complaint 행 ÷ 발송. AXIOM 증빙 요약(LST-36)의 「반송」은 이 둘의 합이다(화면에 적는다). 증빙 블록 v1은 바꾸지 않았다. Slack 경보와는 원장이 달라 맞추지 않는다.
- 기준선: 반올림 전 반송 2%·신고 0.1% 초과를 빨강 ⚠로 표시한다. 캠페인별 최소 발송 표본은 각각 200통·1,000통이다. 「비슷함」 폭(클릭 0.5·열람 1.0·반송 0.3%p), 최소 표본(캠페인 200, 팀·묶음 캠페인 3건 그리고 1,000통), 집계 중 3일은 `frontend/src/stats-definitions.js` 한 곳이다. 「?」와 접힌 정의 표도 같은 항목을 읽는다.
- 소속 팀 중앙값은 해당 캠페인을 포함해 같은 팀의 비교 가능한 캠페인 3건 이상으로 계산한다. 캠페인이 팀 태그 둘이면 두 팀에 다 센다, 없으면 「팀 없음」. 캠페인 화면의 결과 요약은 캠페인 시작 전후 최대 90일을 읽어 중앙값을 낸다(대시보드의 기간과 다를 수 있다).
- 팀 줄은 팀 역할이 있는 **모든 팀**(발송이 없어도 「발송 없음 · 리스트 N개」). 리스트가 삭제된 캠페인은 팀을 모른다(「팀 없음」).
- 리스트 통계는 `출처:` 태그로 묶는다. 출처가 없으면 리스트 ID를 쓴다. `own=true`인 캠페인의 리스트에 출처와 생성일이 포함된다.
- 후속 효과는 원본·후속 양쪽에서 반응한 사람을 한 번만 세어 원본의 발송 수로 나눈다. 후속을 고를 때 사용한 실제 열람·클릭 조건을 옆에 표시한다. 「후속 메일 효과」 카드는 한 쌍을 원본·후속 캠페인의 번호·이름·팀·발송 시각·발송 수, 대상 조건, 「원본만 → 후속까지」 클릭률과 그 차이로 적고 같은 값을 두 번 적지 않는다(LST-82). 원본은 그 기간의 전사 캠페인 목록에서 찾으므로, 고른 기간보다 앞서 나간 원본은 번호와 발송 수만 나오고 「원본만」 클릭률은 없다(서버 응답은 늘리지 않았다). 다른 팀의 쌍도 같은 내용이 보인다. 리스트 이름·수신자·본문은 카드에 없다.

### 서버

`queries/axm_stats.sql`(캠페인, 수신자 묶음, 팀, 발송 겹침), `models/axm_stats.go`, `internal/core/axm_stats.go`(5분 메모리 캐시: 값은 사용자와 무관한 전사 집계이고 가리기는 캐시 뒤 핸들러가 한다), `cmd/axm_stats.go`. 완료된 후속 캠페인의 목록이 바뀌면 같은 기간의 캠페인 집계를 다시 읽고, 기준 시각은 실제 집계 시각을 표시한다. 기간 기본 90일. `from=all`은 전체 이력이며 날짜를 지정하면 시작 포함·끝 제외 구간을 그대로 읽는다. 화면에서 선택한 기간과 직전 기간은 경계가 같다. ③의 카드 데이터는 팀 표·최근 캠페인에 이어 독립적으로 불러온다. `GET /api/stats/campaigns?overlap=true`에서 캠페인별 7일·30일 겹침과 기간 전사·팀별 고유 수신자 집계를 받으며, `id`를 지정하면 캠페인 하나를 읽는다. 겹침과 수신자 묶음은 `axm_campaign_sends`를 사용하며, 겹침은 발송 기록이 95% 이상인 캠페인에서만 계산한다.

### upstream을 따라갈 때

`frontend/src/views/Dashboard.vue`(통째로 바뀜), `Campaign.vue`(결과 요약 한 블록과 import), `CampaignAnalytics.vue`(결과 요약·빈 상태·`?id=` 기본 범위), `cmd/handlers.go`(라우트 두 줄), `models/queries.go`(문장 세 개), `assets/style.scss`(`.st` 블록), `i18n/*.json`(`stats.*`)이 포크 줄이다.

### 검증

`cmd/axm_stats_db_test.go`(숫자·분석 API와 같은 고유 수·팀 둘/없음/삭제된 리스트·공개 범위: 다른 팀 캠페인은 `own=false`, 응답에 리스트 이름·`@` 없음, 열기 403 유지·기간·추적 꺼짐·30명 미만 묶음), `frontend/tests/stats.test.mjs`(분모, 중앙값 3건, 비슷함 폭, 묶음 문턱, 정의 표 완비), `frontend/cypress/e2e/stats-dashboard.cy.js`(고정 응답으로 ①~④·「?」·접힘·팀 걸러내기·다른 팀 단추 없음·결과 요약, 실서버로 API 형태). 로컬 Postgres에서 합성 발송 기록 120만 행으로 90일 조회를 측정했다. 캠페인 기본 응답은 캐시 없이 9.150초에서 1.164초로 줄었다. 독립 카드의 첫 응답은 발송 겹침 2.838초, 국가 2.043초, 주소 나이 2.457초였다.

### 알려진 한계

- 응답 시간 측정 범위는 로컬 합성 발송 기록 120만 행이다. 발송 겹침과 수신자 카드는 기본 응답 뒤에 독립적으로 불러오며, 같은 기간에 5분 캐시를 공유한다.

## 설치·마이그레이션이 기존 데이터를 지우지 않게 (LST-75)

기본 Docker 시작 명령은 `--install --idempotent`, `--upgrade` 순서로 매번 돈다. 예전에는 `settings` 표가 검색 경로에 없으면 "새 DB"로 보고 `schema.sql`(`DROP TABLE IF EXISTS … CASCADE`)을 실행했다. `DROP … IF EXISTS`는 검색 경로에서 처음 만나는 같은 이름을 지우므로, 구독자·관리자·설정이 있는 DB도 `settings`만 없으면 지워졌다(빈 스키마가 `public`보다 앞에 있거나, 다른 앱이 같은 이름의 표를 쓰는 DB도 마찬가지).

- **`--install --idempotent`**: `schema.sql`이 만들거나 지우는 이름(표·구체화 뷰·색인·타입)이 검색 경로의 어느 스키마에도 없을 때만 설치한다. 있으면 `settings.migrations`에 버전이 기록돼 있을 때 "이미 설치됨"으로 건너뛰고, 아니면 아무것도 바꾸지 않고 `refusing to install`로 실패한다(시작 명령의 `&&`가 거기서 멈춘다). 타입은 종류(enum·복합·도메인·범위)와 상관없이 이름이 겹치면 거부한다(`DROP TYPE … CASCADE`가 그 타입을 쓰는 다른 앱의 열까지 지우므로). 두 컨테이너가 같이 시작해도 단계마다 트랜잭션 잠금(advisory xact lock)을 잡아 한 번만 설치하고, 단계 사이에 연결을 붙들지 않아 `db.max_open=1`에서도 돈다.
- **설치는 두 번의 트랜잭션**이다. ① `schema.sql`과 표시 행(`axm.install_pending`), ② 샘플 목록·구독자·템플릿·캠페인·관리자 계정·표시 행 삭제·마이그레이션 버전 기록. 버전은 맨 마지막에 같이 기록되므로 중간에 멈춘 설치가 "최신 버전"으로 남지 않는다. 다시 실행하면 표시 행이 있고 데이터가 한 줄도 없는 DB만 ②부터 이어 하고, 샘플 데이터가 중복되지 않는다. `LISTMONK_ADMIN_*` 값이 잘못됐으면 아무것도 쓰기 전에 실패한다.
- **`--upgrade`·시작 점검**: `settings` 표는 있는데 기록된 마이그레이션이 하나도 없으면 v0.4.0부터 전부 돌리지 않고 멈춘다(`errNoMigrationRecord`). 중단된 설치면 `--install --idempotent`로 끝내고, 기록이 사라진 DB면 `settings.migrations`를 백업이나 알려진 버전으로 복구한다. `settings`가 아예 없던 v0.7.0 이전 DB는 예전처럼 업그레이드된다.
- **그대로인 것**: `--idempotent` 없는 `--install`은 문서화된 초기화(전부 지우고 새로 설치)다. 시험(`cmd/install_db_test.go`)은 시험마다 따로 만든 DATABASE 안에서만 돌아 `public`의 표·데이터가 지켜지는지 직접 확인한다.

## 가져오기 상태 API (LST-97)

NEWS-67 조사에서 드러난 구멍: 가져오기 진행 상태는 앱 메모리에만 있어, 재시작·이미지 교체 뒤에는 늘 `none`이다. 그래서 교체 뒤의 「가져오기 없음」은 교체 직전 상태의 증거가 아니다. 상태 API 는 포크에 새로 넣는 기능이다(「보안·결함 패치만」 원칙의 예외, 이강주 결정 2026-12-03). 스키마·마이그레이션 변경은 없다.

### API 와 권한
- `GET /api/import/subscribers/status` → `{"data": {…}}`. 권한은 **`subscribers:import_status` 또는 `subscribers:import`**(Super Admin 은 늘 통과)다.
- `subscribers:import_status`(새 권한, `permissions.json` 의 subscribers 묶음, 역할 화면에 체크박스로 나온다)는 **이것 하나만** 읽는다. 가져오기 시작(`POST /api/import/subscribers`)·중지/지움(`DELETE`)·진행 `GET /api/import/subscribers`·`/logs`·`/rejected`·`POST /api/subscribers/address-check`는 그대로 `subscribers:import`만 받는다 — 조회 전용 권한으로는 403. 조회 전용 API 사용자는 이 권한 하나만 가진 역할로 만든다(리스트 권한 없음).
- 응답에 **파일 이름·리스트 이름·주소·가져오기 로그·거절된 행은 없다**(리스트는 개수만). 감사 행이 파일 이름을 안 담는 원칙과 같다.

### 응답
```
checked_at                      확인한 시각(UTC, RFC 3339. 아래 시각은 모두 UTC)
app.version, app.booted_at      이 프로세스의 버전·시작 시각
current                         이 프로세스 메모리의 상태(재시작하면 비어 none 이 된다)
  status      none|importing|stopping|stopped|finished|failed
  running     importing 또는 stopping 이면 true
  import_id, imported, total, started_at, finished_at
last                            감사 기록(axm_audit_log)에서 읽은 마지막 가져오기. 시작 행이 없으면(12개월 보존 밖·한 번도 없음) null
  outcome     finished|stopped|failed|interrupted|running|no_end_row
  started_before_boot   시작 시각이 app.booted_at 보다 앞이면 true
  start   {audit_id, at, username, mode, lists(개수), overwrite_userinfo, overwrite_subscription_status}
  stop    {audit_id, at, imported, total} 또는 null     (중지 요청)
  finish  {audit_id, at, status, imported, total, reason} 또는 null   (끝 행)
audit_error                     감사 기록을 못 읽었을 때만 `audit_query_failed`(이때 last 는 null, current 는 채워진다. 호출은 200)
```
`outcome` 은 이 순서로 정한다: ① 끝 행(`import.finish`)이 있으면 그 `status`. ② 끝 행이 없고 이 프로세스가 가져오기를 돌리는 중이며 시작이 `booted_at` 이후면 `running`. ③ 그 밖은 `no_end_row` — `started_before_boot=true`이면 「이 프로세스가 뜨기 전에 시작됐고 끝 기록이 없다 = 재시작·종료로 끊겼을 가능성」, `false`이면 「이 프로세스에서 시작됐는데 끝 기록도 진행 상태도 없다」 — 메모리 상태가 `finished`인데 끝 행이 아직 안 쓰인 아주 짧은 순간(끝 행은 통계 뷰 갱신보다 먼저 쓴다)이거나 이상이다. 몇 초 뒤 다시 읽어 같으면 이상으로 본다. `last`는 가장 최근 `import.start` 행과 그 뒤(id 가 더 큰) 중 **같은 가져오기 번호(`detail.import_id`)를 가진** `import.stop`·`import.finish` 행이다. start·stop·finish 행 모두 `import_id`를 담는다(이 변경 전 행은 번호가 없어 순서로만 짝짓는다). 앞 가져오기의 끝 행이 늦게 쓰여 다음 가져오기의 시작 행 뒤에 오더라도 다음 가져오기의 끝으로 읽지 않는다. 감사 시각은 DB 시계, `booted_at` 은 앱 시계다.

### 끝 행 구멍 메우기
끝 행(`import.finish`)은 예전에 importer 의 `PostCB`에서만 썼다. 그래서 ZIP 풀기·CSV 열기·읽기 실패(importer 는 `failed`로만 바꾸고 `PostCB`를 부르지 않는다)와 가져오기 도중 앱이 내려가는 경우에 끝 행이 없었다. 지금은:
- ZIP 풀기 실패 → `{status: failed, total: 0, reason: extract}`, CSV 열기·읽기 실패(`cmd/import.go`의 `loadImportCSV`) → `{status: failed, reason: load}`. 사유는 고정 단어이고 경로·파일 이름·오류 원문을 넣지 않는다.
- 앱 종료·설정 저장에 따른 재적재(`closeApp`)에서 가져오기가 `importing`·`stopping`이면 `{status: interrupted, reason: shutdown}` 한 행. `mgr.Close()` 뒤 `db.Close()` 앞에서 쓰고 2초 시한을 둔다(8초 종료 창을 잡아먹지 않게). 가져오기 고루틴을 멈추거나 기다리지는 않는다. `imported`는 종료 시점까지 확정(커밋)된 수이고 그때 열려 있던 배치는 들어 있지 않다.
- **한 가져오기에 끝 행은 한 번만** 쓴다(`App.importEndedID`). importer 의 `PostCB`·위 두 경로가 모두 `auditImportEnd`를 거치고, 가져오기 번호가 같으면 두 번째는 쓰지 않는다. `PostCB`로 가는 `importStatusTpl`에 `AxmImportID`를 더했다(메일 템플릿은 안 쓴다).
- PostCB 는 끝 행을 **통계 뷰 갱신(`RefreshMatViews`)보다 먼저** 쓴다. 뷰 갱신이 오래 걸려도 끝 행이 그동안 비지 않게 하려는 것이다.
- 끝 행을 쓰는 시점의 행위자는 그때의 `importBy`(가장 나중에 가져오기를 시작한 사용자)다. 늦게 쓰인 끝 행은 다음 가져오기를 시작한 사용자 이름으로 남을 수 있다(upstream 이전부터 있던 한계, 이 변경에서 고치지 않았다).
- 새 감사 action 은 없다(`import.finish`의 status 값이 `interrupted`로 늘었다). 감사 화면의 「가져오기」 영역 필터에 그대로 잡히고, 라벨은 i18n `audit.value.interrupted`(en·ko)·`audit.detail.reason` 등을 추가했다(`stopped`·`failed`도 라벨이 없어 영어로 보이던 것을 함께 채웠다).

### 한계
- **SIGKILL·종료 대기 0초**(Railway 기본)로 SIGTERM 직후 죽으면 `interrupted` 행이 안 남는다. 이 경우를 `no_end_row`+`started_before_boot=true`가 잡는다. DB 가 이미 닫혔거나 2초 안에 못 쓴 경우도 같다.
- 이미지 교체는 새 컨테이너가 뜬 뒤 옛 것을 내린다. 그 겹치는 몇 초 동안 옛 프로세스에서 시작된 가져오기는 새 프로세스에서 `no_end_row`+`started_before_boot=false`(「이상」)로 보일 수 있다. 잠시 뒤 다시 읽어 같으면 끊긴 것으로 본다.
- 종료 때 가져오기를 마무리하거나(이미 읽은 행 커밋) 끊긴 가져오기를 되돌리지는 않는다. `current`는 재시작하면 `none`이다(메모리) — 증거는 `last`다.
- LoadCSV 가 실패하면 `Session.Start` 고루틴이 `subQueue`를 기다린 채 남는 upstream 동작은 그대로다(이 변경이 건드리지 않았다).

### 기존 응답이 늘어난 칸, 롤백
- `subimporter.Status`에 `started_at`·`finished_at`(시작·끝 시각, 메모리)을 더했으므로 기존 `GET /api/import/subscribers`와 `DELETE` 응답에도 두 칸이 같이 나간다. 화면(`Import.vue`)은 모르는 칸을 쓰지 않아 화면은 그대로다. 새 칸일 뿐 기존 칸의 모양·뜻은 바꾸지 않았다.
- 이전 이미지로 되돌리면 status 라우트가 없어 404 다. 역할에 저장된 `subscribers:import_status` 문자열은 해가 없지만, **이전 이미지에서 그 역할을 편집해 저장하면 「모르는 권한」으로 400**일 수 있다(`cmd/roles.go`가 `permissions.json`으로 검증). 롤백하면 그 역할에서 권한을 빼거나 역할을 그대로 둔다. 감사 화면은 `interrupted`를 라벨 없이 영어로 보일 뿐이다.

### upstream 을 따라갈 때
포크 줄: `permissions.json` 한 줄, `internal/auth/models.go`의 상수 한 개, `cmd/handlers.go` 라우트 한 줄, `cmd/import.go`의 `loadImportCSV`·ZIP 실패 한 줄, `cmd/main.go`의 `importEndedID`·`bootedAt`·`closeApp` 한 줄, `internal/subimporter/importer.go`의 `StartedAt`·`FinishedAt`·`markEndedLocked`·`AxmImportID`(템플릿). 새 파일은 `cmd/axm_import_status.go`·`cmd/axm_import_audit.go`다.

### 조회 전용 API 사용자 만들기(운영 작업, 별도 승인)
설정 → 사용자 → 역할에서 「가져오기 상태 조회」 역할을 `subscribers:import_status` 하나만 체크해 만들고, API 사용자 한 명에 그 역할을 준다(리스트 역할 없음). 토큰은 금고에 보관한다.

### 검증
`cmd/axm_import_status_test.go`(`outcome` 판정·감사 행 읽기, DB 없음), `cmd/axm_import_status_db_test.go`(권한 — 라우트 표를 읽어 조회 전용 권한이 status 외 6개 라우트에서 403, 실제 가져오기 뒤 `finished`, 진행·중지, 깨진 ZIP·CSV 끝 행 한 개, 종료 때 `interrupted` 한 개, 끝 행 없음·`started_before_boot`, 감사 읽기 실패 시 200, 응답에 파일·리스트 이름·주소 없음), `internal/subimporter/axm_status_time_test.go`.

## 팀별 SES 테넌트 헤더 (LST-108)

팀 캠페인을 보낼 때 `X-SES-TENANT: <발송자 팀의 테넌트>` 를 자동으로 붙인다. SES 계정 하나를 팀 여럿이 쓸 때 팀마다 평판·정지를 따로 두려는 것이다. 발송 엔진·메신저를 고치는 기능이고 「보안·결함 패치만」 원칙의 예외다(이강주 결정 2026-12-05, 범위는 이 절의 기능 하나). 마이그레이션은 **`v6.2.1-axm.27`** 이다.

**화면은 없다**(이강주 결정 2026-12-05: 테넌트 표시·입력 화면 불필요). 팀→테넌트 매핑은 팀 역할 행(DB)에 두고 **기존 팀 API** 로, 스위치·기본값은 **전용 API** 로만 정한다. 팀 화면·발송 확인 창·설정 화면은 이 기능을 모른다. 대신 무엇이 정해졌는지는 감사 기록(`campaign.start`·`campaign.schedule` 의 `ses_tenant`)과 표 `axm_campaign_ses_tenants` 로 본다.

### 규칙
- **테넌트는 캠페인을 시작·재개·예약한 사람의 팀 것이다.** 리스트의 팀 태그가 아니다. 같은 리스트 둘을 두 팀이 각각 보내면 이름이 다르다. 팀의 테넌트는 팀 역할 행(`roles.axm_ses_tenant`, NULL 가능, `^[A-Za-z0-9_-]{1,64}$`, 앞뒤 공백은 지운다)에 두고 `POST/PUT /api/teams` 의 `ses_tenant` 로 정한다(`PUT` 에서 칸을 빼면 그대로, 빈 문자열이면 지운다). 같은 이름을 여러 팀이 써도 된다.
- **규칙 A (이름 정하기)**: `core.SESTenantFor(campID, userID)` 하나. 입력은 SQL `axm-ses-tenant-inputs` 하나가 한 번에 읽는다. 상태 변경(같은 트랜잭션, 행 잠금 뒤)과 시험 발송이 모두 이 함수만 부른다. 순서: 메신저가 `email`/`email-*` 가 아니면 `not_email` → 스위치 꺼짐이면 `off` → running·scheduled 면 저장된 스냅숏 → draft 또는 기록 없는 paused 면 사용자의 팀, 기록 있는 paused 면 기록된 팀 → 팀 테넌트가 있으면 `team`, 팀 테넌트가 비면 기본값(`default_empty_team`), 팀이 없으면 기본값(`default_no_team`), 기본값도 없으면 `none`(헤더 없음, 계정 단위로 나간다).
- **스냅숏**: 표 `axm_campaign_ses_tenants`(캠페인당 한 행: 팀, 시작한 사용자, 시각, `tenant`, `tenant_source`). draft·paused 가 running·scheduled 로 바뀔 때만 `UpdateCampaignStatus` 트랜잭션 안에서 쓴다(`core.confirmSESTenant`). 발송은 이 스냅숏만 읽는다. 팀 테넌트나 사용자 팀이 나중에 바뀌어도 이미 시작·예약한 캠페인은 안 바뀌고, 재개·재예약할 때 다시 정한다. 사람이 보고 확인하는 단계가 없으므로 「확인한 이름과 비교」하는 409 는 없다. 스위치가 꺼져 있을 때 시작·예약해도 **시작한 사람의 팀은 기록**한다(`tenant` 는 NULL, `tenant_source` 는 `off`). 그래서 일시정지했다가 스위치를 켠 뒤 재개하면 기록된 팀의 테넌트가 정해진다(기본값으로 떨어지지 않는다). 메신저가 SMTP 가 아니어도(Postback 으로 예약) 시작한 사람의 팀은 기록한다. 예약된 캠페인을 저장할 때 스냅숏을 다시 확정하는 경우는 하나뿐이다: Postback 으로 예약해 `not_email` 로 기록된캠페인을 SMTP 로 바꿀 때다(저장 전 메신저가 SMTP 가 아니었던 경우만. 기록된 팀 유지, 기록이 없으면 저장한 사람의 팀). .27 이전에 SMTP 로 예약된 캠페인은 기록이 없고, 제목만 저장해도 계속 없다(계정 단위 발송). 제목·본문·예약 시각만 고치거나 다른 팀 사용자가 저장하거나 그동안 스위치가 꺼졌어도 예약할 때 확정한 테넌트는 그대로다. 사용자 없는 내부 호출(userID 0)은 기록하지 않는다.
- **규칙 B (붙이기)**: 작업자가 메시지를 `Push` 에 넘기기 **직전**에 `Manager.sesTenantFor` 가 **그 메시지마다 DB 에서 스위치를 읽어** 정한다. 스냅숏이 비어 있지 않고 스위치가 켜져 있을 때만 붙인다. 읽지 못하면 꺼진 것으로 본다(**fail-closed**, 10초에 한 번 로그). 캐시가 없으므로 어느 인스턴스에서든 끄기가 성공한 뒤 **새로 인계되는** 메일(캠페인·시험 모두, 큐에서 기다리던 것 포함)에는 헤더가 안 붙는다. 이미 메신저에 넘긴 메일은 예외다. 비용은 테넌트가 있는 캠페인 메시지 하나당 `settings` 한 행의 기본 키 조회 한 번이다(테넌트가 없는 메시지는 읽지 않는다).
- **메신저(`internal/messenger/email/axm_ses_tenant.go` `axmBuildHeaders`)**: 서버 헤더(단, `X-Ses-Tenant` 는 뺀다) → 메시지 헤더(캠페인 메시지는 `X-Ses-Tenant`·`X-Ses-Configuration-Set` 을 건너뛴다) → 헤더 이름이 RFC 5322 field-name 이 아니거나 값에 CR/LF 가 있으면 버린다(한 번만 로그) → 마지막에 `m.AxmSESTenant` 를 `Set`(형식이 맞을 때만). 즉 사용자 헤더가 테넌트를 덮거나 두 줄로 만들 수 없다. 스위치와 상관없이 늘 동작한다.
- **트랜잭션 API(`/api/tx`)와 시스템 메일은 테넌트를 붙이지 않는다.** 호출자가 `headers` 로 직접 넣은 `X-SES-TENANT`·`X-SES-CONFIGURATION-SET` 은 지금처럼 그대로 나간다(공개 기능). 스위치는 이 기능이 붙이는 헤더만 끈다.
- **막는 것**: 캠페인 헤더에 `X-SES-TENANT`·`X-SES-CONFIGURATION-SET`·이름이 field-name 이 아닌 것·값에 CR/LF 가 있는 것은 저장할 때 400(`campaigns.headerNotAllowed`)이고, SQL 로 넣은 것은 시작·예약할 때 400 이다(기존 오류 알림으로 보인다). SMTP 서버 헤더의 `X-SES-TENANT` 는 설정 저장이 400(`settings.smtp.sesTenantHeader`)이다.

### 스위치와 기본값 (전용 API, 화면 없음)
- `GET`/`PUT /api/settings-ses-tenant`(`settings:get`/`settings:manage`). 키 `axm.ses_tenant_enabled`(기본 false)·`axm.ses_tenant_default`(기본 빈 문자열)는 `models.Settings` 에 없어서 일반 설정 저장(화면의 설정 저장 포함)으로 덮어쓸 수 없고, `PUT /api/settings/:key` 로 보내면 400(`settings.useSesTenantAPI`)이다.
- 본문에 `enabled` 가 없으면(`{}` 포함) 400 이다: 비어 있는 요청이 끄기로 읽히지 않는다.
- **끄기**(`{"enabled":false}`, 기본값 그대로)는 `revision` 없이 늘 적용된다(비상 끄기는 실패하면 안 된다). 켜기·기본값 변경은 `revision`(두 행 `updated_at` 중 큰 값)이 지금과 같을 때만 적용하고 아니면 409(`settings.sesTenantChanged`)다 — 먼저 `GET` 으로 읽은 `revision` 을 그대로 보낸다. 두 행을 `FOR UPDATE` 로 잠그고 한 트랜잭션에서 쓴다. 감사 기록 `settings.update` 에 바뀐 키가 남는다.

### 이미지를 올리는 순간 달라지는 것 (스위치와 상관없이)
스위치는 꺼진 채 올라가지만, 아래는 **스위치와 무관하게** 이미지 교체 때부터 동작한다. 이전(.26)은 이것들을 막지 않았고 그대로 SMTP 로 보냈다.
- 캠페인 헤더에 `X-SES-TENANT`·`X-SES-CONFIGURATION-SET`, 헤더 이름에 field-name 이 아닌 글자, 값에 줄바꿈이 있으면 **저장·시작·예약이 400** 이다. 메신저도 캠페인 메일에서 두 예약 헤더를 떼고, 이름·값이 잘못된 헤더를 떨어뜨린다(모든 메일).
- SMTP 서버 설정의 `X-SES-TENANT` 헤더는 메신저가 떼고, 설정 저장(전체·키별 모두)은 400 이다.
- 트랜잭션 API(`/api/tx`)의 헤더는 그대로 나간다.
- 팀 API 가 `ses_tenant` 를 받는다. 마이그레이션 .27 이 돈다.
이 때문에 **올리기 전에** 지금 그 헤더를 쓰는 곳이 있는지 본다(있으면 교체 뒤 그 캠페인이 멈추거나 헤더 없이 나간다):
- 캠페인: `SELECT id, name, status FROM campaigns WHERE headers::text ILIKE '%ses-tenant%' OR headers::text ILIKE '%ses-configuration-set%';`
- SMTP 서버: `SELECT value::text FROM settings WHERE key = 'smtp' AND value::text ILIKE '%ses-tenant%';`

### 운영 반영 순서 (스위치를 켜기 전까지 테넌트 헤더는 붙지 않는다)
`API` 호출은 관리자 계정 또는 `settings:manage`·`roles:manage` 가 있는 API 사용자로 한다(`Authorization: token 사용자:토큰`). `$H` = 앱 주소.
1. **이미지를 올린다.** 마이그레이션 .27 이 돌고 스위치는 꺼진 채다(헤더 없음, 지금과 같다).
2. **SES 쪽 테넌트가 이미 있는지 확인한다**(SES 에 쓰는 것은 이 이미지의 일이 아니다). 팀별 이름을 정한다.
3. **팀별 값을 넣는다.** 팀마다: `curl -sS -X PUT "$H/api/teams/<팀ID>" -H "Authorization: token $T" -H 'Content-Type: application/json' -d '{"name":"<팀 이름 그대로>","user_role_id":<기본 사용자 역할 ID>,"ses_tenant":"<테넌트 이름>"}'`. 팀 ID·이름·역할 ID 는 `GET /api/teams` 에 있다. 이름이나 역할을 바꾸지 않도록 지금 값을 그대로 보낸다.
4. **확인 SQL 로 팀별 값을 눈으로 본다**(빈 팀은 기본값 또는 계정 단위가 된다): `SELECT id, name, axm_team_tag, axm_ses_tenant FROM roles WHERE axm_team_tag IS NOT NULL ORDER BY name;`
5. **스위치를 켠다**(필요하면 기본 테넌트도 함께). 먼저 `curl -sS "$H/api/settings-ses-tenant" -H "Authorization: token $T"` 로 `revision` 을 읽고: `curl -sS -X PUT "$H/api/settings-ses-tenant" -H "Authorization: token $T" -H 'Content-Type: application/json' -d '{"enabled":true,"default":"<기본 테넌트 또는 빈 문자열>","revision":"<읽은 revision>"}'`. 팀이 없거나 테넌트가 없는 사용자의 캠페인은 기본값으로, 기본값도 없으면 헤더 없이(계정 단위로) 나간다.
6. **첫 캠페인을 본다.** `SELECT c.id, c.name, t.tenant, t.tenant_source, t.team_set_at FROM axm_campaign_ses_tenants t JOIN campaigns c ON c.id = t.campaign_id ORDER BY t.team_set_at DESC LIMIT 20;` (`tenant_source` 가 `none` 이면 그 캠페인은 헤더 없이 나간다 — 시작한 사람의 팀에 값이 없고 기본값도 없다.) 감사 화면의 `campaign.start`·`campaign.schedule` 행에도 `ses_tenant` 이름·출처가 있다. 받은 메일 원문에서 `X-SES-TENANT` 를 한 번 본다.
- **스위치를 켜기 전에 이미 running·scheduled 인 캠페인은 스냅숏이 없어 계정 단위로 나간다.** 예약해 둔 것은 다시 예약해야 테넌트가 붙는다. paused 는 재개할 때 정해진다.
- 저장된 캠페인 헤더에 예약 헤더가 있는지 본다(있으면 시작·예약이 거절된다): `SELECT id, name FROM campaigns WHERE headers::text ILIKE '%ses-tenant%' OR headers::text ILIKE '%ses-configuration-set%';`

### 비상 끄기
**헤더를 멈추려면 스위치를 끈다.** 모든 인스턴스가 메시지마다 DB 를 읽으므로, 끄기가 성공한 **다음에 인계되는** 메일부터 헤더가 안 붙는다(캠페인·시험 모두, 큐에서 기다리던 것 포함).
- API(리비전 불필요): `curl -sS -X PUT "$H/api/settings-ses-tenant" -H "Authorization: token $T" -H 'Content-Type: application/json' -d '{"enabled":false}'`
- API 를 못 쓰면 SQL 한 줄(같은 속도로 반영된다. 메시지마다 DB 를 읽는다): `UPDATE settings SET value = 'false'::jsonb, updated_at = NOW() WHERE key = 'axm.ses_tenant_enabled';`
- 테넌트가 정지돼 SES 거절이 쌓이면 자동 일시정지(`pipe.go`)가 걸린다. SES 에서 테넌트를 재개한 뒤 캠페인을 재개한다. 급하면 스위치를 끄고 재개한다(재개가 스냅숏을 NULL 로 다시 정한다). 다시 보내는 범위는 LST-20 규칙(맨 끝에 연달아 실패한 수신자만 다시 시도)이다.
- 이전 이미지로 되돌릴 때는 새 칸·표가 그대로 남아도 해가 없다(옛 코드는 읽지 않는다). 지우려면(참고용, 서두르지 않는다): `DROP TABLE axm_campaign_ses_tenants; ALTER TABLE roles DROP COLUMN axm_ses_tenant; DELETE FROM settings WHERE key IN ('axm.ses_tenant_enabled','axm.ses_tenant_default');` 와 `migrations` 설정의 마지막 항목 `v6.2.1-axm.27` 제거.

### 발송 엔진 변경 위치 (upstream 을 따라갈 때 볼 곳)
- `internal/manager/manager.go`: 작업자에서 `Push` 앞 한 줄(`out.AxmSESTenant = m.sesTenantFor(msg.Campaign)`), 실패 로그의 테넌트. `pipe.go`: 자동 일시정지 로그의 테넌트. 나머지는 새 파일 `internal/manager/axm_ses_tenant.go`.
- `internal/messenger/email/email.go`: 헤더 병합 한 줄이 `axmBuildHeaders` 호출로 바뀌었다(`net/textproto` import 제거).
- `cmd/manager_store.go`: `NextCampaigns` 가 스냅숏을 `Campaign.AxmSESTenant`(`db:"-"`)에 채운다. 읽기에 실패하면 `nil, err`(테넌트 없이 보내지 않는다).
- `internal/core/campaigns.go`: `UpdateCampaignStatus` 는 `UpdateCampaignStatusBy(…, starterID)` 의 얇은 껍데기가 됐고, 상태 UPDATE 앞에서 `confirmSESTenant` 를 부른다. `cmd/campaigns.go`: 상태 PUT 이 시작한 사용자를 넘기고, 시험 발송이 `SESTenantFor` 를 부르고, 헤더를 검사한다.
- 새 파일: `internal/core/axm_ses_tenant.go`, `cmd/axm_ses_tenant.go`, `queries/axm_ses_tenant.sql`, `internal/migrations/v6.2.1-axm.27.go`. 팀 API 의 `ses_tenant` 칸(`cmd/axm_teams.go`, `internal/core/axm_teams.go`, `queries/axm_teams.sql`)과 감사 기록의 `ses_tenant` 도 바뀌었다. 프론트 변경은 없다.

### 마이그레이션 .27
`roles.axm_ses_tenant VARCHAR(64) NULL`, 표 `axm_campaign_ses_tenants`(`campaign_id` PK→`campaigns` CASCADE, 팀·시작한 사용자·시각, `tenant`, `tenant_source`), 설정 두 행(`ON CONFLICT DO NOTHING`). `schema.sql` 에 같은 블록이 있고(「Keep this block identical」 주석) 설치 DROP 목록에 표가 있다. CI `upgrade` 잡이 칸 수와 두 설정 행을 단언한다.

### 한계
- 화면이 없어 「팀에 테넌트를 안 넣었다」가 눈에 띄지 않는다. 그 캠페인은 조용히 기본값 또는 계정 단위로 나간다. 위 「운영 반영 순서」의 4·6번(확인 SQL)과 감사 기록의 `tenant_source` 로 본다.
- 스위치를 다시 켜도 꺼진 동안 시작한 캠페인의 스냅숏은 NULL 이다(다음 재개·재예약 때부터 붙는다). 확인하지 않은 테넌트로 나가지 않게 하려는 것이다.
- 팀 테넌트를 바꿔도 이미 시작·예약한 캠페인은 안 바뀐다. 재시작·재예약해야 한다.
- 팀원이 아닌 사용자(관리자 등)는 기본값을 쓰고, 기본값이 없으면 헤더 없이 나간다.
- 시험 발송은 시험을 보낸 사용자의 팀 규칙을 쓰고, 저장된 메신저가 아니라 **요청이 정한 메신저**로 SMTP 인지 가린다(Postback 으로 저장된 초안을 SMTP 로 시험해도 테넌트가 붙는다).
- 테넌트가 있는 캠페인 메시지마다 DB 를 한 번 읽는다. 읽기가 실패하면 그 메시지는 테넌트 없이 나간다(fail-closed).

### 검증
`internal/messenger/email/axm_ses_tenant_test.go`(가짜 SMTP: 사용자 헤더·서버 헤더로 테넌트를 못 바꿈, 형식 불량 거절), `cmd/axm_ses_tenant_db_test.go`(규칙 A 표, 스냅숏, 팀·헤더 API, 전용 설정 API, 끄기가 대기 중인 메시지에 닿음, 읽기 실패 시 끈 것으로 봄, 실제 SMTP 까지), `frontend/cypress/e2e/ses-tenant.cy.js`(API 만: 팀 테넌트·전용 설정 API·헤더 거절, 받은 편지함에서 팀별 `X-SES-TENANT`·기본값·끈 뒤 헤더 없음).

## 첨부 합계 크기 발송 전 검사 (LST-126)

SES 는 메일 한 통을 base64 인코딩 뒤 40MB 까지 받고, 넘으면 받는 사람 전원에 554 를 돌려준다. 그러면 캠페인은 「완료, 0명 발송」으로 끝난다(2026-12-16 #134/#136 과 같은 모양). 업로드 한 건당 5MB 제한만으로는 파일 여러 개를 막지 못해, 보내기 전에 메일 한 통의 크기를 잰다.

### 설정

- `[app] axm_max_message_bytes` (환경 변수 `LISTMONK_app__axm_max_message_bytes`), 단위 **바이트**, 앱이 뜰 때 한 번 읽는다. 바꾸면 재시작해야 한다.
- 없으면 기본 **38,000,000**. SES 한도 40,000,000 에서 2,000,000(5%)을 뺐다: SES·중계가 덧붙이는 헤더(DKIM 서명, Received 등)와 추정이 보지 못하는 차이(구독자마다 달라지는 개인화)를 위한 여유다. 한도와 정확히 같은 크기는 통과한다.
- `_`·`,` 구분자는 허용한다(`38_000_000`, `38,000,000`). 숫자가 아니거나 0 이하이면 검사를 끄지 않고 로그를 남긴 뒤 기본값을 쓴다.

### 무엇을 재나

- 메일을 실제로 만드는 코드(이메일 메신저 `internal/messenger/email`)로 첨부를 뺀 메일을 만들어 그 바이트 수(H)를 재고, 파일마다 base64 크기 `4×ceil(n/3)+2×ceil(n/57)`(76자 줄 + CRLF)를 더한다(A). 합계 A+H 는 로컬 SMTP 가 받은 DATA 바이트와 같다(`axm_message_size_test.go`). 파일 내용은 복사하거나 다시 인코딩하지 않는다.
- 헤더: 캠페인·SMTP 서버의 헤더, List-Unsubscribe, Reply-To, SES 테넌트. 판정(아래)은 변경이 기록한 테넌트를 발송기처럼 읽는다. 편집기·확인 창의 추정은 그 사용자에게 규칙이 주는 테넌트와 이미 기록된 테넌트 중 긴 쪽으로 센다(스위치가 켜져 있을 때). SMTP 서버가 여럿이면 가장 큰 쪽.
- 본문: 발송과 같이 렌더한다(추적 링크·추적 픽셀·사업자정보 푸터 포함, 링크는 등록하지 않고 같은 길이의 자리표시 UUID). 첨부 파일과 `data-embed` 인라인 이미지(CID) 모두 센다.
- 발송 전 검사(편집기·확인 창·상태 API·예약 실행)는 예시 구독자(`demo@listmonk.app`)로 렌더한다. 예시 구독자에 없는 속성 때문에 렌더가 실패하면 제목·헤더는 따로, 본문은 템플릿 고정부 + 원문 본문, 대체 본문은 원문으로 센다. 첨부는 어느 경우든 전부 센다.
- 발송 중에는 구독자마다 렌더한 메일을 큐에 넣기 직전에 잰다(먼저 상한 추정치로 걸러, 넘을 수 있을 때만 메일을 만든다).
- SMTP 가 아닌 메신저(HTTP postback)는 재지 않는다.
- **파일이 하나도 없는 메일**(첨부도 인라인 이미지도 없음)은 크기로 막지 않는다. 줄일 파일이 없고, LST-126 전과 같이 보낸다.
- 파일을 읽지 못해 크기를 모르면 통과가 아니다: 시작·재개·예약과 예약 유지 저장은 「메일 크기를 확인하지 못했습니다: …」로 400, 확인 창은 같은 문구의 차단 줄(`size.failed`). 발송기도 그 파일로는 보내지 못한다.

### 판정은 최종 상태 하나로 (2026-12-17 이강주 결정)

리뷰가 다섯 번 연속 「검사한 값과 실제로 저장되는 값이 다르다」를 찾았다(첨부·태그 누락, 동시 저장, 빈 배열/nil, `media` 생략, 템플릿 해제). 그래서 요청 값으로 재는 방식을 버리고 다음으로 바꿨다.

1. **판정은 변경 트랜잭션 안에서, 변경이 남긴 캠페인 하나로만 한다.** 예약을 유지하는 저장·시작·재개·예약은 캠페인 행을 잠그고 변경을 쓴 **뒤**, 같은 트랜잭션에서 발송기의 쿼리(`axm-campaign-for-send-check`: 발송기가 쓸 템플릿, 없으면 기본 템플릿, 파일)와 기록된 SES 테넌트로 캠페인을 다시 읽어 잰다(`core.judgeSending` → `App.judgeSize` → `manager.JudgeCampaignSizeIn`). 넘거나 잴 수 없으면 400 이고 변경 전체가 되돌아간다. 다른 요청이 먼저 쓴 값(빠진 `tags`·`media`)·템플릿 해제·보내는 사람 변경도 이 읽기에 들어 있다. 잠금 전에 재고 판을 비교하던 장치(409)는 없앴다. 파일 행도 그 트랜잭션의 연결로 읽는다(작은 연결 풀에서 두 번째 연결을 기다리지 않게).
2. **발송기는 같은 계산으로 한 번 더 막는다.** 예약 실행·시작 때 후보를 `manager.JudgeCampaignSize`(위와 같은 함수, 파일만 풀 연결로 읽음)로 재고, 발송 중에는 메일마다 잰다(아래 표). 공유 템플릿이나 파일이 예약 뒤에 바뀐 경우를 여기서 막는다.
3. **편집기 알림과 확인 창 숫자는 같은 계산의 참고 표시다.** 판단은 서버가 1·2에서 한다. 태그·파일은 저장과 같은 함수(`core.NormalizeSendFields`: 태그 정규화, 파일은 한 번씩·있는 것만·정렬, 없으면 nil)로 정리해 센다. 편집기는 바뀌지 않은 태그를 보내지 않아 저장된 값을 그대로 센다. 남은 차이: 화면에서 고를 수 없는 「템플릿 비우기」를 API 로 한 저장은 편집기 추정에 반영되지 않는다(판정은 반영한다).

### 막는 곳 (같은 문구: 「첨부를 포함한 예상 메일 크기가 53.6MB로 한도 38.0MB를 넘습니다. 첨부를 줄여 주세요.」)

화면과 거절 문구의 크기는 MB(1,000,000바이트) 소수 첫째 자리, 반올림이다(승인된 화면 v1 의 조건). 한도를 넘는 크기가 반올림으로 한도와 같아 보이면 다를 때까지 자릿수를 늘린다(38,000,001바이트 → 「38.000001MB로 한도 38.000000MB」). API 응답에는 정확한 바이트(`estimated_bytes`, `limit_bytes`)가 같이 있고, 편집기의 크기 표기에 마우스를 올리면 바이트가 보인다. 로그와 감사 기록은 바이트다.

| 경로 | 동작 |
|---|---|
| 시작·재개·예약 (`PUT /api/campaigns/:id/status`) | 다른 검사와 상태 변경을 마친 뒤, 커밋 전에 바뀐 캠페인으로 판정. 넘으면 400, 아무것도 바뀌지 않음 |
| 예약을 유지하는 저장 (`PUT /api/campaigns/:id`) | 저장을 쓴 뒤, 커밋 전에 저장된 캠페인(남은 상태가 예약일 때)으로 판정. 넘으면 400, 저장 전체(최근 발송 규칙 포함) 되돌림. 초안·일시정지 저장은 막지 않는다(시작·재개 때 판정) |
| 예약 실행(스캔) | 후보를 읽어 재고 확인한 판(xmin)만 시작. 넘으면 시작한 적 없으면 초안(`campaign.unschedule`), 있으면 일시정지(`campaign.pause`) + 시스템 감사 기록. 그 사이 취소·변경된 캠페인은 건드리지 않음 |
| 발송 중 | 넘는 구독자의 메일을 큐에 넣기 전에 멈추고 일시정지. 앞서 보낸 사람까지가 체크포인트, 재개하면 그 사람부터 |
| 테스트 발송 | 요청 전체를 먼저 재서 하나라도 넘으면 400, 아무것도 보내지 않고 횟수·감사 기록 없음 |
| 트랜잭션 메일 (`POST /api/tx`) | 첨부가 있으면 받는 사람 전원을 렌더·검사한 뒤 보냄. 여러 명 + 첨부는 요청 전용 임시 파일(소유자만 읽기, 끝나면 삭제)에 렌더 결과를 두고 다시 렌더하지 않고 보냄. 첨부가 없으면 예전처럼 한 통씩 렌더하는 대로 보냄(메모리에 쌓지 않음) |

### 화면과 API

- `POST /api/campaigns/:id/message-size` — 편집 중인 값(저장 전 파일 포함)으로 크기만 잰다(참고 표시, 판단에 쓰지 않음). 쓰는 것 없음. 권한은 캠페인 읽기. 크기는 저장된 파일에서 읽고 클라이언트 값은 믿지 않는다.
- `GET /api/campaigns/:id/preflight` — `current_size` {estimated_bytes, limit_bytes, exceeded}, 넘으면 `size.exceeded` 차단 줄. `last_size_block`.
- `GET /api/campaigns/:id`, 저장 응답(`PUT /api/campaigns/:id`) — `last_size_block` {blocked_at, phase, estimated_bytes, limit_bytes, message}. 발송기가 크기로 멈춘 마지막 기록이며, 그 뒤 시작·재개·예약·일시정지·취소가 있으면 지난 일로 보고 null. 감사 로그 보존(12개월)이 지나도 null.
- 편집기: 제목 아래(탭 밖)에 넘음 알림, 파일이 있으면 현재 크기/한도 한 줄(예 「33.5MB / 한도 38.0MB」), 파일 칸 옆에도 같은 문구. 파일·메신저가 바뀌면 바로, 그 밖의 편집은 입력이 멈추면 다시 잰다.
- 확인 창(목록·편집기 공통): 넘으면 제목 「메일이 너무 커서 보낼 수 없습니다」와 차단 줄, 버튼 꺼짐. 이전 크기 차단이 있으면 「이전 크기 차단」(때·단계·그때 문구)과 「현재 예상 크기」를 따로 보인다.

### 감사 기록

시스템 행(`user_type='system'`), detail 은 `uuid`, `reason=message_size_exceeded`, `phase`(`before_send` | `after_personalization`), `blocked_at`, `estimated_bytes`, `limit_bytes` 만. 받는 사람·파일·내용은 남기지 않는다. 기록 쓰기가 실패해도 캠페인은 멈춘다(상태만 바꾸고 로그).

## 발송 전 빠질 수신자·발송 한도 (LST-127)

발송 전 확인 창(LST-48)에 줄이 늘고, 캠페인 화면에 「발송 중 빠진 사람」 알림이 생긴다. **아무것도 막지 않는다**(경고·안내뿐). 마이그레이션·새 테이블은 없고, 새 설정은 `[app] axm_daily_send_quota` 하나다.

### 확인 창의 새 줄

점검 줄 순서는 기존 줄 → 수신거부 줄 뒤에 추가 정보 줄 → 끝에 빠진 사람·한도 줄이다. 화면은 수준(막음·경고·통과·안내) 순으로 다시 늘어놓는다. 새 줄의 숫자만 천 단위 쉼표를 쓴다(승인 시안 S1).

- `attribs.missing`: 캠페인(제목·본문·대체 본문·템플릿·사용자 정의 헤더)이 `.Subscriber.Attribs`에서 읽는 항목 중 비어 있는 사람이 있으면 경고(「N명은 … 비어 있습니다」, 항목별 인원), 없거나 모든 항목에 기본값이 있으면 통과. 표준 항목(`axm_standard_attribs.json`)은 이름을 붙이고 다섯 개까지 적은 뒤 「외 N개」.
- `attribs.uncounted`(안내): 빈 사람 수를 시간 안에 세지 못했거나 센 사람 수가 창의 인원과 다르면 숫자 없이 「세지 못했습니다」.
- `attribs.unknown`(안내, 승인 D4): 읽는 항목을 알아낼 수 없는 부분(구독자 정보를 통째로 넘기거나 `range`로 도는 등)이 있으면 그 부분은 세지 않고 「확인할 수 없어 세지 않았습니다」.
- `subject.novalue`·`header.novalue`(경고): 제목이나 헤더가 빈 값에서 `<no value>`를 찍는다. 추가 정보가 없는 구독자로 렌더링한 결과를 보이고, 실제 받는 사람 중 그 항목이 빈 사람이 있거나 표본이 그렇게 받을 때만 낸다.
- `render.skip`(경고, 변형 `skipKey`·`skipFunc`·`skipAny`): 본문을 만들 수 없는 사람이 있다. 추가 정보 없는 구독자와 실제 받는 사람 표본 10명을, 발송기가 읽을 수 있는 상태마다 렌더링한다. 오류 위치(부분·행)와 함수(`gt`·`upper` 등)를 적고, 표본 중 오류가 난 사람에게서 어떤 항목을 빼면 오류가 나는지 찾아 그 항목을 적는다. **빠질 사람 수는 내지 않는다**(전원을 렌더링해야 알 수 있다). 표본 몇 명 중 몇 명인지만 적는다.
- `skips.recorded`(안내, 재개 창): 이 캠페인이 지금까지 빠뜨린 사람 수와 사유별 인원(아래 기록).
- `quota.ok`·`quota.over`·`quota.overWithOthers`·`quota.scheduled`·`quota.unknown`: 아래 「발송 한도」.
- `window.limit`(안내, 승인 D5): listmonk 자체 발송 속도 제한(`message_sliding_window`)이 켜져 있으면 그 값. 닿으면 기다렸다 보내므로 메일이 빠지지 않는다.

재개 창의 다시 읽기 비교(`fingerprint`, 이제 `send-confirm.js`)에서 한도 줄과 속도 제한 줄은 수준만 비교한다(남은 양은 누가 보내기만 해도 바뀐다).

### 읽는 항목 찾기 (`internal/manager/axm_attrib_reads.go`)

발송기처럼 컴파일한 템플릿의 파스 트리를 읽는다. `.Subscriber.Attribs.a.b`, `index .Subscriber.Attribs "a"`, 그 값을 담은 변수, `with` 안의 `.`, 이름 있는 템플릿에 넘긴 메시지를 따라간다. **감싸졌다고 보는 것은 넷뿐이다**: `| default …`, `default … X`, `or`, 그 항목 자신을 보는 `if`·`with` 안. 애매하면 감싸지지 않은 것으로(경고 쪽으로), 따라갈 수 없으면 「확인할 수 없음」으로 둔다. 그래서 `{{ if not .Subscriber.Attribs.k }}`처럼 빈 값이 문제 되지 않는 읽기에도 「비어 있음」 경고가 뜬다(조심하는 쪽의 오차). 중첩 항목은 경로로 센다(`org.name`). text/template의 사실(시험으로 고정): 없는 키를 찍으면 오류가 아니라 `<no value>`, `gt`는 없음·null·빈 글자·숫자 글자에서 오류, `upper`는 없음·null에서 오류, 부모가 없는 중첩 키는 오류 없이 `<no value>`, 부모가 글자면 오류.

### 빈 사람 수 (`axm-preflight-empty-attribs`, `Core.CountEmptyAttribs`)

창의 「보낼 사람」과 **같은 사람**을 센다: `axm-preflight-audience`의 자격 규칙(일반·동적 리스트, 옵트인, 차단 제외, 재개의 체크포인트·발송 기록, 최근 제외 규칙, 후속 보류)을 같은 뜻으로 옮겨 적었다. **인원 쿼리를 바꾸면 이것도 바꾼다.** 센 사람 수가 창의 인원과 다르면 숫자를 버린다. `TestPreflightAudienceMatchesSend`·`TestEmptyAttribsOverTheWindowsPeople`·`TestFollowupPreflightLeavesOutWhoWouldBeHeld`가 경우마다 같은지 본다. 비어 있음은 동적 리스트 조건과 같이 없음·null·`[]`, 그리고 공백뿐인 글자다(0·false·`{}`는 값). 경로는 10개까지, 읽기 전용 트랜잭션, 4초 제한. 인원 집계와 **나란히**(다른 연결로) 돈다.

### 발송 중 빠진 사람 기록

본문 오류로 건너뛴 사람(`pipe.go`의 렌더링 오류 분기)과 메일 서버가 거절한 사람(승인 D3, `manager.go` 작업자의 오류 분기)을 메모리에서 세고, 체크포인트가 지나간 것만 확정해 감사 기록에 `campaign.send_skips`(시스템 행)로 남긴다. 늘었을 때만, 많아야 5분에 한 행(`manager.Config.SkipRecordEvery`), 그리고 캠페인이 끝나거나 멈출 때(일시정지·취소·앱 종료) 한 행. 행에는 회차(run), 마지막 행인지, 본문 오류 수, 거절 수, 사유(종류별 많은 순 다섯 + 「그 밖」)가 있다. **사유에 값은 남기지 않는다**: 본문 오류는 부분·행·열·함수 이름만, 거절은 응답 코드와 고정 문구(SES 응답)만 남기고, 남기는 글도 `ScrubAuditText`를 거친다. 기록이 실패해도 발송은 계속하고 다음 기회에 다시 쓴다.

- 화면: 캠페인 화면 탭 위의 노란 알림(`CampaignSendSkips.vue`). `GET`·`PUT /api/campaigns/:id`와 preflight 응답의 `send_skips`(`Core.GetSendSkips`: 회차를 합친 수, 마지막 기록 시각, `minimum`). 일시정지·발송 중이면 「지금까지 확정된 수」.
- 회차의 첫 기록은 첫 빠짐 뒤의 첫 진행 저장(1초마다)에 쓰고, 그 뒤로는 많아야 5분에 한 행이다.
- `minimum`: 마지막 행이 없는 회차가 있으면(강제 종료) 「N명 이상」이다. 발송 중이면 지금 보내는 회차만 뺀다. 그 회차는 이 앱의 발송기가 알려 주고(`Manager.SendRun`), 모를 때만 마지막으로 기록한 회차를 뺀다. 그래서 강제 종료 뒤 새 회차가 아직 기록하지 않았어도 바로 「이상」이 붙는다. 강제 종료 때는 마지막 기록 뒤의 것(많아야 5분치)을 잃는다.
- **한계: 한 행도 못 쓰고 죽은 회차는 흔적이 없다.** 첫 빠짐과 다음 저장 사이(1초 안쪽)에 앱이 강제 종료되면 알림도 「이상」 표시도 없다. 그런 캠페인의 받지 못한 사람은 「빠진 수신자 찾기」(LST-19 절)의 조회로 찾는다. 완료 로그의 `recorded`가 `to send`보다 작은데 알림이 없으면 이 경우다.
- 이 기록은 「빠진 수신자 찾기」(LST-19 절)의 조회를 대신하지 않는다: 그 조회는 사람을 찾고, 이 기록은 수와 사유를 보인다.

### 발송 한도 (승인 D1·D2·D6)

- 설정: `[app] axm_daily_send_quota`(환경 변수 `LISTMONK_app__axm_daily_send_quota`), **기본값 없음**. 없거나 0 이하·숫자 아님이면 한도를 비교하지 않고 `quota.unknown`(안내)에 사용량만 보인다. 값은 릴리스 때 운영 환경 변수로 넣는다(이 태스크 밖). 시험·트랜잭션·시스템 메일은 세지 않으므로 실제 한도보다 조금 낮게 넣는다. 지난 24시간 사용량과 보내는 중·예약된 다른 캠페인의 남은 수는 **받는 사람 수**다(원장은 한 사람에 한 행). Cc·Bcc 사본은 이번 발송에만 곱한다. 그래서 사본이 붙은 캠페인이 지난 24시간에 나갔으면 사용량이 SES가 센 수보다 작게 잡혀 「한도 안」이 실제보다 넉넉하다. 사본을 쓰는 운영이면 그만큼 한도를 더 낮게 넣는다. 원장 행은 구독자를 지우면 함께 지워진다(`ON DELETE CASCADE`). 그래서 지난 24시간에 받은 사람을 지우면, 메일은 이미 나갔는데도 사용량이 그만큼 줄어든다(리뷰 재현: 3,000명을 지우자 86,282 → 68,282).
- 사용량: 발송 원장(`axm_campaign_sends.sent_at`)의 **이동 24시간**(지금, 예약이면 예약 시각 기준). SES 한도는 달력 하루가 아니어서 자정에 줄지 않는다. listmonk와 Cairn 둘 다 원장에 쓴다.
- 이번 발송: 보낼 사람 × (1 + 고정 Cc·Bcc 주소 수).
- 다른 캠페인(**합계만, 이름·번호는 응답에 없다**): 보내는 중(`to_send − sent`), Cairn이 맡은 캠페인(일시정지 + 태그 `발송:cairn` + 시작한 적 있음, 자격 인원 − 원장. 보내는 중과 실패로 멈춘 것을 가르지 못해 둘 다 센다), 예약 캠페인(예약 시각 앞뒤 24시간, Cairn 태그 제외, 자격 인원 − 원장, 최근 제외·후속 보류는 빼지 않는다). **Cairn에서 예약한 캠페인은 listmonk DB에 없어 넣지 못하고 문구에 「포함되지 않습니다」라고 적는다.**
- 줄: 한도 안이면 `quota.ok`(통과), 이번 발송만으로 넘으면 `quota.over`, 다른 캠페인과 합쳐 넘으면 `quota.overWithOthers`, 예약이면 `quota.scheduled`(넘으면 경고, 아니면 안내 — 「발송 시각의 남은 한도는 지금 확정할 수 없습니다」), 읽기 실패·3초 초과면 `quota.unknown` 경고. 창은 실패해도 열린다.
- **넘으면 지금 어떻게 되나**(격리 환경 측정, LST-127 계획): SES가 454(`Daily message quota exceeded`)로 거절한 메일은 다시 보내지 않는다. 오류가 `max_send_errors`에 닿아야 일시정지하고, 그 전에 받는 사람이 끝나면 캠페인은 「완료」로 보인다. 그래서 `quota.over` 문구가 그 값을 적고, 0(끄기)이면 `overNoPause` 문구다. 거절된 사람은 위 기록에 「메일 서버 거절」로 남는다.
- **Cairn 의존**: 「일시정지 + `발송:cairn`」은 Cairn 발송기(newsletter 레포 `apps/cairn/server/internal/mailer/campaign_job.go`, bf8ee2e 기준)의 약속이고 이 레포의 시험으로 지켜지지 않는다. Cairn이 상태·태그 규칙을 바꾸면 이 합계가 틀린다(LST-123의 시작·재개 막기도 같은 약속에 기댄다).

### 측정 (합성 40만 명, 로컬 Postgres 17.7, Postgres 2코어·앱 4코어, 다른 작업이 함께 도는 PC)

창 전체(핸들러, 5회 중앙값, 같은 날 예약된 다른 캠페인 3개가 각 40만 명). 데이터는 사람마다 읽는 항목에 값이 있다(k2–k9 전원, company 80%, follower 50%):

| | 읽는 항목 0개 | 1개 | 5개 | 10개 | 예약 캠페인, 10개 |
|---|---|---|---|---|---|
| 변경 전 | 0.37초 | 0.38초 | 0.37초 | 0.38초 | 0.42초 |
| 변경 뒤 | 0.40초 | 0.47초 | 0.71초 | 1.14초 | 1.28초 |
| 변경 전, 발송 원장 1,520만 행 | 0.38초 | 0.33초 | 0.38초 | 0.34초 | 0.34초 |
| 변경 뒤, 발송 원장 1,520만 행 | 0.53초 | 0.61초 | 0.90초 | 1.20초 | 1.33초 |

- **늘어난 시간은 많아야 1.0초다**(예약 창, 항목 10개, 원장 1,520만 행. 계획의 기준은 1초 이내). 항목 5개까지는 0.6초 이내다.
- 원장 1,520만 행 조건은 24시간 안에 40만 행이 있어, 한도 때문에 하루 10만 통을 넘지 못하는 운영보다 무겁다.
- 한도 읽기는 따로 재면 0.5초, 원장 1,520만 행에서 0.8초다. 예약 캠페인 창에서만 예약된 다른 캠페인의 인원을 센다. 지금 보내기 창은 보내는 중인 캠페인의 남은 수만 읽는다.

**처음 잰 값이 틀렸던 이유(리뷰 2회차).** 처음에는 아무에게도 없는 항목(k2–k9)으로 쟀다. 없는 값은 읽는 비용이 거의 없어 「10개」가 실제로는 2개를 잰 셈이었다. 값이 있는 데이터로 다시 재자 창이 약 1.8초(리뷰 환경 2.5초) 늘어 기준을 넘었다. 그래서 계획 7절대로 세는 방법을 줄였다. 값을 JSONB로 꺼내 네 번 비교하던 것을 `#>>` 한 번(글자)과 `BTRIM` 비교로 바꿨다. 빈 배열과 글자 "[]"는 그 경우에만 `JSONB_TYPEOF`로 가른다. 판정 결과는 같다(`TestEmptyAttribsCount`). 세기만 따로 재면 40만 명·항목 10개에서 1.85초가 0.65초가 됐다. 키 상한(10개)과 항목별 수는 그대로 두었다.

**한계.** 처음 쓴 쿼리는 경로마다, 사람마다 하위 쿼리가 돌아 40만 명에서 34초가 걸렸다. 지금은 한 번 읽고 해시로 조회하며, 인원 집계와 나란히 돈다. 사람이 더 많거나 항목이 더 많은 캠페인은 비례해 늘고, 4초를 넘으면 숫자 없이 「세지 못했습니다」가 된다.

**측정 시험.** `AXM_PREFLIGHT_BENCH=400000`의 `TestPreflightSpeed`는 세기와 한도를 따로 재고, `TestPreflightWindowSpeed`는 창 전체를 잰다(`AXM_QUOTA_BENCH_ROWS`로 원장 크기를 정한다). 변경 전 값은 기준 커밋에서 이 시험의 `// after only` 줄을 빼고 같은 데이터로 쟀다.

### 업스트림을 따라갈 때 볼 곳

`internal/manager/pipe.go`의 렌더링 오류 분기(`noteRenderSkip`)·`save`·`cleanup`, `progress.go`의 `doneWith`·`takeFailed`, `manager.go` 작업자의 발송 오류 분기(`sendReason`)와 `Close`, `message.go` `render()`의 `RenderError` 감싸기. 새 파일은 `internal/manager/axm_attrib_reads.go`·`axm_send_skips.go`, `internal/core/axm_preflight_attribs.go`·`axm_send_quota.go`·`axm_send_skips.go`, `cmd/axm_preflight_lines.go`, `queries/axm_send_skips.sql`, `CampaignSendSkips.vue`.

## 차단 상태 공통 기반 (LST-117, `.29`)

LST-113(차단 규칙) 0단계. 「차단되면 구독이 끝난다」는 상태를 DB에 한 번 정의하고, 이후 단계(LST-113 1~5단계)가 그 위에 얹힌다. **다운그레이드 불가, 백업 복원으로 복구** (아래 「복구」).

### 규칙
- **차단 커밋 뒤 차단된 사람의 활성 구독 행은 0개다**(라이브 `subscriber_lists`와 휴지통 `axm_deleted_list_subs` 모두).
- 차단이 끝낸 행은 지우지 않고 남긴다: `status = unsubscribed`, `axm_inactive_by_block = true`, `axm_block_prev_status` = 끝나기 전 상태 (**기계적 비활성**).
- 사람이 직접 한 거부는 `unsubscribed`이고 플래그 false, 이전 상태 NULL (**실제 거부**). 전파(`axm_propagate_draw_unsub`)는 실제 거부만 뽑기 원본·뽑은 리스트로 퍼뜨린다.
- **차단을 풀기만 해서는 행이 되살아나지 않는다**(되살리는 것은 사람이 하는 새 추가·확인).
- 제약 `axm_inactive_by_block_unsub`(두 표 모두): `(플래그 AND unsubscribed AND 이전 상태 있음) OR (NOT 플래그 AND 이전 상태 없음)`.

### 쓰는 쪽 표 (표 A, 라이브/휴지통)
| 쓰기 | 부모가 차단 아님 | 부모가 차단됨 |
|---|---|---|
| 새 행, 활성 | 그대로 저장(플래그 열은 비움) | 라이브: 행을 만들지 않음 / 휴지통: `unsubscribed`/true/이전 상태로 저장 |
| 새 행, 실제 거부 | 저장 | 일반 리스트: 만들지 않음 / 동적 리스트: 제외 행 저장 / 휴지통: 그대로 |
| 새 행, 기계적 비활성 | 저장 | 라이브는 **복원 설정(`axm.restore_list`)이 있을 때만** 저장, 없으면 안 만듦 / 휴지통 저장 |
| 기계적·실제 거부 → 활성 | 허용(플래그 열 지움) | 라이브: 건너뜀(행 그대로) / 휴지통: **실제 거부 행은 건너뜀(그대로)**, 기계적 행은 새 이전 상태로 저장 |
| `subscriber_id` 옮기기 | 새 부모 기준으로 위와 같음 | 같음(라이브는 활성 행이면 건너뜀). **이미 `unsubscribed`인 행은 따라간다**: 부모 키를 바꾸면 외래 키 `ON UPDATE CASCADE`가 자식 키를 바꾸는데, 이것을 건너뛰면 행이 옛 키에 고아로 남아 그 키를 다시 쓰는 다른 사람에게 붙는다(`TestBlockedKeyChangeMovesRows`) |
| 활성 → `unsubscribed`(실제 거부) | 저장, 전파 | (정리가 이미 끝냄) |
| 차단 커밋 | 지연 트리거 `axm_block_cleanup_ins/_upd`: 부모를 `FOR UPDATE`로 잠그고 라이브·휴지통 행을 전부 `FOR UPDATE`로 잠근 뒤 **새 문장**에서 활성 행을 기계적 비활성으로 바꾼다. 전파는 일어나지 않는다. |
| 차단 → 해제(같은 트랜잭션) | 행은 기계적 비활성으로 남고 되살아나지 않음 | |

### 쓰는 쪽 잠금 (표 B)
- **R1 (고친 규칙)** 새 행을 쓰는 가드(라이브·휴지통)는 부모를 `FOR KEY SHARE`로 잠근 **다음 문장에서** 상태를 읽는다. 한 문장에서 `SELECT status ... FOR KEY SHARE`로 잠그며 읽으면, 키가 아닌 열(`status`)을 바꾸는 UPDATE를 기다린 뒤에도 **갱신 전 행**을 돌려줘 차단 커밋 뒤에 활성 행이 생긴다(PostgreSQL, 단계 0에서 6칸으로 재현).
- **R2** 같은 행을 바꾸는 쓰기(옵트인 확인, ON CONFLICT 갱신, 휴지통 UPDATE)는 행 잠금만으로 차단과 줄을 선다. 차단의 커밋 정리가 그 행을 `FOR UPDATE`로 기다린다.
- **R3** 차단 쪽은 ① 부모 `FOR UPDATE` → ② 모든 행 잠금 → ③ 활성 행 정리의 순서이고, 관리자 차단 경로는 ①을 앞 문장으로 먼저 한다(`blockLocked`, LST-112). 반송·편집 화면·이메일 변경·직접 `UPDATE`는 상태만 바꾸고 **커밋에서 ①~③이 기다린다**(반송은 더 이상 "기다리지 않는다": 그 사람에게 쓰는 추가가 있으면 그 추가가 끝날 때까지 **커밋이** 기다린다).
- 표 B: 쓰기 12종 × 차단 2종(Bf: 앞 문장 `FOR UPDATE`, Bn: 상태만 갱신) × 겹침 6종(`TestBlockRaces`) = 144칸, 모두 직렬 순서가 말하는 결과와 같고 불변식(차단된 사람의 활성 행 0, 실제 거부 보존)을 지킨다.
- **교착이 나는 직접 SQL 모양**: 같은 사람의 기존 행을 갱신한 뒤 새 행을 추가하는 쓰기(`mix`, 뽑기 목록의 실제 해지가 동적 원본 제외 행을 넣는 `dynun`) × Bf 겹침 V1에서 PostgreSQL이 40P01로 **차단 쪽**을 끝낸다(다시 실행하면 쓰기→차단 순서로 정상). 앱 경로는 이 모양을 만들지 않도록 `axm-key-share-subscribers`(사람 ID 순 `FOR KEY SHARE`)를 같은 트랜잭션 첫 문장으로 먼저 건다: `AddSubscriptions`, `UnsubscribeLists`, `UnsubscribeListsByQuery`. `RecordBounce`, `ConfirmOptionSubscription`는 40P01/40001이면 트랜잭션을 3번까지 다시 한다(`inRetriedTx`). `UnsubscribeByCampaign`은 차단·비차단 모두 사람을 `FOR UPDATE`로 먼저 잠가 같은 사람의 추가가 쓴 행을 본다(`TestLinkUnsubscribeSeesRunningAdd`).

### 경로별로 달라진 것
- **관리자 차단·편집 화면의 차단·주소를 차단 주소로 바꾸기·반송 차단·가져오기 차단 모드**: 자식 행 `UPDATE`가 없다. 상태만 바꾸고 커밋 정리가 기계적 비활성으로 만든다 → **뽑기 원본으로 퍼지지 않는다**(LST-112 절의 「진짜 해지는 퍼진다」는 이 경로들에 더는 해당하지 않음). 편집 문장(`update-subscriber-with-lists`, `axm-update-subscriber-lists`)은 **차단된 상태로 저장되면 목록에서 빠진 소속도 지우지 않는다**(전에는 지움: 실제 거부 행까지 사라짐).
- **메일 링크 수신거부(`unsubscribe-by-campaign`)**: 사람의 거부다. 활성이든 기계적 비활성이든 모든 행이 **실제 거부**가 된다(플래그·이전 상태 비움). 같은 링크를 다시 눌러도 행이 안 바뀐다.
- **관리자의 리스트 해지·수신 설정 화면**: 활성 행만 바꾼다(기계적 비활성 행은 그대로).
- **순서 동등성**: 같은 사람에 대해 「링크 해지 → 차단」과 「차단 → 링크 해지」의 결과 행이 같다(동적 원본이 더블 옵트인 기준 리스트일 때도, `TestUnsubOrderEquivalence`). 동적 원본 소속 판정은 기계적 비활성 행의 이전 상태로 하고 부모의 차단 여부는 보지 않는다.
- **휴지통**: 저장·복원 쿼리가 두 열을 복사한다. 휴지통 가드(`axm_block_trash_subscription`)가 차단된 사람의 활성 쓰기를 기계적 비활성으로 저장한다. 복원은 `axm.restore_list`로 새 해지 전파를 막는 것은 그대로다.
- `axm_unsubscribe_blocked_email`(.9)는 없앴다. 주소를 차단 주소로 바꿔 차단하는 경우도 같은 커밋 정리가 한다.

### 마이그레이션 `v6.2.1-axm.29`
- 열 4개(`IF NOT EXISTS`), 함수·트리거 교체(`axm_block_subscription`, `axm_block_trash_subscription`, `axm_block_cleanup`, `axm_propagate_draw_unsub`), **현재 차단된 사람의 활성 행(휴지통 포함)을 기계적 비활성으로 채움**(이미 `unsubscribed`인 행은 실제 거부로 둔다 — 예전 차단이 만든 것인지 사람이 한 것인지 구별할 수 없으므로 보수적으로), 제약은 `NOT VALID` 뒤 `VALIDATE`, 설정 `axm.block_state_since`(처음 실행한 시각, 다시 실행해도 안 바뀜). schema.sql의 같은 블록과 글자까지 같다(`TestDynamicDBMigrationParity`가 열·제약·트리거 정의까지 신규 설치와 비교).
- **재실행해도 안전**하다(`TestBlockMigrationBackfill`가 두 번 돌려 행·설정이 안 바뀜을 확인).
- **차단 전 상태를 모르는 행은 만들 수 없다**: 이 마이그레이션 뒤에 생기는 기계적 비활성 행만 이전 상태를 가진다.

### 복구: 다운그레이드 불가, 백업 복원으로 복구
- 이전 이미지로 되돌려도 새 열·제약·트리거는 DB에 남는다. 옛 쿼리는 차단 때 자식 행을 직접 `unsubscribed`로 바꾸는데, 새 트리거 아래에서 그것은 **실제 거부**(플래그 false)가 되어 뽑기 원본으로 퍼지고 이전 상태도 남지 않는다. **그래서 되돌리는 SQL(제약 제거·`.28` 트리거 복원)은 만들지 않았고, 복구는 마이그레이션 직전 백업을 복원하는 것뿐이다.**
- 운영 순서: ① 이미지를 올리기 **직전에** DB 백업(`pg_dump`, SELECT 권한만 있는 역할로도 가능)을 받아 둔다 ② 올린다(부팅에서 `.29`가 한 번 돈다) ③ 문제가 있으면 앱을 내리고 그 백업을 복원한 뒤 **이전 이미지**로 띄운다. 백업을 받은 뒤 쌓인 변경(구독·발송 기록 등)은 복원하면 사라진다.
- 복원 리허설(실제 이미지, 임시 PG17): 옛 이미지 `v6.2.0-axm.15`로 설치·시험 데이터를 넣고 SELECT 전용 역할로 `pg_dump` → 새 이미지로 `--upgrade` 두 번(두 번째는 무변화) → 덤프를 복원하면 행·거부·집계·마지막 마이그레이션(`.26`)이 마이그레이션 전과 같고 옛 이미지가 그 DB에서 기동하며, 복원본에 `.29`를 다시 돌리면 첫 업그레이드와 같은 행이 된다(보고서 §4, 20단계 통과).

### 운영에 들어가는 순간 / HOLD-MERGE
- 이 변경은 병합·배포되면 다음 부팅에서 `.29`가 돈다. **LST-113의 나머지 단계(차단 경로·가져오기·화면)가 이 기반 위에 올라올 때까지 병합을 보류**하는 것을 권한다(`axm.block_state_since`가 켜진 시각이다).
- 운영에서 영향을 보는 읽기 전용 SQL은 보고서 「7. 운영 영향 조회」(`reports/listmonk/117/report.md`)에 있다.

### 측정 (4 CPU 컨테이너, 3회 평균, .28 스키마 대비 .29, 구독 행 약 63만)
- 조건 일괄 추가 10만 명 5.36 → 6.86초(+28%), ID로 1,000명×2리스트 추가 102 → 134ms(+31%, 선잠금 문장 제외 +23%), 가져오기 5만×2 6.67 → 8.14초(+22%), **뽑기 1만 명 369 → 500ms(+36%)**.
- 차단 1명 7.0 → 7.1ms(+1%), 1,000명 72 → 130ms(+81%), 5만 명 3.2 → 6.2초(+92%), **조건 차단 10만 명 5.9 → 11.6초(+98%)**. **여러 사람을 한 번에 차단하는 비용과 뽑기는 한도(+30%)를 넘고, ID 추가는 +31%로 경계다.** LST-117 보고서 §5에 원인과 대안이 있고 진행 여부는 사람이 정한다.
- `.29` 마이그레이션: 행 128만 3천 개(차단자 활성 행 15만 3천)에서 첫 실행 1.4초, 재실행 0.3초(직접 측정, 추정 아님). 반송 한 건이 10만 명 추가를 기다리는 시간은 그 추가가 끝날 때까지(측정에서 8.4초).

### 알려진 한계
- **휴지통 복원의 경쟁 틈(5단계로 넘김)**: 복원 쿼리(`axm-trash-restore-subs`, `internal/core/axm_trash.go`)는 휴지통 행을 읽어 라이브에 쓴다. 복원이 부모 행 잠금에서 기다리는 동안 다른 트랜잭션이 그 사람을 차단→해제까지 커밋하면, 복원은 기다리기 전에 읽은 **옛 상태**(활성)를 라이브에 쓰고 휴지통 원본은 정리로 `unsubscribed`/true가 되어 서로 달라진다(재현: 복원 쿼리가 부모 잠금을 기다리는 사이 차단→해제 커밋 → 라이브 `confirmed`/false, 휴지통 원본 `unsubscribed`/true). 차단은 활성 행 0개 규칙이 `subscribers` 차단 시점에만 지켜지므로 그 뒤 복원된 활성 행은 다음 차단까지 남는다. 앱에는 이 순서를 막는 경로가 아직 없다. LST-113 5단계에서 복원이 부모를 먼저 `FOR KEY SHARE`로 잠그고 읽도록 고친다.
- 휴지통 가드는 새 행·부모 옮기기에만 부모를 잠근다. 같은 행의 UPDATE와 차단의 커밋 정리는 행 잠금(R2)으로 줄을 선다.
- 정리는 사람 한 명당 행 수에 비례하고(인덱스 `subscriber_id`), 지연 트리거가 사람마다 돌기 때문에 한 번에 많은 사람을 차단하면 느려진다(측정 아래).
- 동적 원본 제외 행(`ds`)은 이미 기준 리스트의 행과 뽑은 리스트의 행을 실제 거부로 만든다(LST-112 이전부터의 동작). 차단 전에 그 행이 있던 사람의 기준·뽑은 리스트 행은 차단 뒤에도 실제 거부로 남는다.

### 시험
- `internal/core/axm_block_state_db_test.go`: 제약, 차단 경로 9종의 정리, 편집·팀 경로가 생략한 소속을 지우지 않음, 메일 전체 수신거부, 수신 설정이 비활성 행을 안 바꿈, 같은 트랜잭션 차단→해제, 해지/차단 순서 동등성, 표 B 144칸(`TestBlockRaces`), 반송 커밋 대기, 링크 해지가 진행 중 추가를 봄, 휴지통 가드, 잠금 순서 5종, 마이그레이션 채움·재실행. 한 연결이 락에서 막혀 실패해도 정리 단계가 멈추지 않도록 시험의 연결은 취소하고 백엔드를 끝낸 뒤 닫는다.
- 기존 시험(`axm_draws_blocklist*_test.go`)의 기대를 새 규칙으로 바꿨다: 차단된 사람의 원본 행은 `unsubscribed`+플래그(시험 도우미 `status()`가 "blocked:<이전 상태>"로 읽음).
