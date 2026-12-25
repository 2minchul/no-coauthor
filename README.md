# no-coauthor

Claude Code가 `git commit` 메시지에 `Co-Authored-By` 줄을 넣으려 하면 그 커밋을 막고, 그 줄을 빼고 다시 커밋하라고 Claude에게 알려 주는 훅용 CLI입니다.

## 동작

Claude Code의 `PreToolUse` 훅으로 실행됩니다. Claude Code는 도구를 실행하기 직전에 이 프로그램을 띄우고, 실행하려는 명령을 JSON으로 표준 입력에 넣어 줍니다.

```json
{
  "hook_event_name": "PreToolUse",
  "tool_name": "Bash",
  "cwd": "C:\\Users\\PC\\workspace\\some-repo",
  "tool_input": { "command": "git commit -m \"...\"" }
}
```

| 상황 | 종료 코드 | 결과 |
| --- | --- | --- |
| `git commit`이 아니거나 해당 줄이 없음 | 0 | 그대로 실행 |
| `git commit` 메시지에 Claude의 `Co-Authored-By`가 있음 | 2 | 커밋이 막히고, 표준 오류의 안내문이 Claude에게 전달됨 |
| 입력을 읽을 수 없음 (JSON 아님 등) | 0 | 그대로 실행 (다른 명령을 막지 않기 위해) |

검사하는 곳:

- 명령 문자열 전체 (`-m "..."`, heredoc, PowerShell here-string 포함)
- `-F <파일>` / `--file=<파일>`로 넘긴 메시지 파일

기본값은 `Claude` 또는 `anthropic`이 들어간 `Co-Authored-By`만 막습니다. 사람 공동 작성자까지 모두 막으려면 `--all`을 붙입니다.

## 빌드

```powershell
go build -o bin\no-coauthor.exe .
go test ./...
```

## 훅 등록

`%USERPROFILE%\.claude\settings.json` (모든 프로젝트) 또는 프로젝트의 `.claude\settings.json`의 `hooks.PreToolUse` 배열에 아래 항목을 추가합니다. 이미 다른 `PreToolUse` 항목이 있으면 배열에 하나 더 넣으면 됩니다. `command`의 경로는 빌드한 exe의 위치로 바꿉니다.

```json
{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash|PowerShell",
        "hooks": [
          {
            "type": "command",
            "command": "C:\\Users\\PC\\workspace\\no-coauthor\\bin\\no-coauthor.exe",
            "args": ["hook"],
            "timeout": 5
          }
        ]
      }
    ]
  }
}
```

`args`가 있으면 Claude Code가 셸을 거치지 않고 exe를 바로 실행합니다. 모든 `Co-Authored-By`를 막으려면 `"args": ["hook", "--all"]`로 바꿉니다.

## 직접 시험

```powershell
'{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"git commit -m \"x\" -m \"Co-Authored-By: Claude <noreply@anthropic.com>\""}}' | .\bin\no-coauthor.exe hook
$LASTEXITCODE   # 2
```

## 한계

- 편집기에서 직접 쓰는 메시지(`git commit`만 실행)나 스크립트 안에서 만드는 메시지는 명령 문자열에 보이지 않아 잡지 못합니다.
- `cd other && git commit -F msg.txt`처럼 디렉터리를 옮긴 뒤 상대 경로 파일을 쓰면 파일을 찾지 못해 통과시킵니다.

## 참고: 원천에서 끄는 설정

Claude Code 설정(`settings.json`)에는 이 줄을 아예 붙이지 않게 하는 `attribution` 항목이 있습니다. 이 항목으로 먼저 끄고, 훅은 그래도 들어오는 경우를 막는 안전망으로 같이 쓰는 것을 권합니다.

| 키 | 다루는 것 | 기본값 | 끄는 값 |
| --- | --- | --- | --- |
| `attribution.commit` | 커밋 메시지 끝의 `Co-Authored-By: <모델 이름> <noreply@anthropic.com>` 줄 | 붙음 | `""` |
| `attribution.pr` | PR 본문의 `🤖 Generated with [Claude Code](https://claude.com/claude-code)` 줄 | 붙음 | `""` |
| `attribution.sessionUrl` | 커밋의 `Claude-Session` 줄과 PR 본문의 세션 주소 | `true` | `false` |
| `attribution` | 위 세 가지 전부 | 설정 없음 | `false` |

세 가지를 한 번에 끄기 (Claude Code v2.1.281 이상):

```json
{ "attribution": false }
```

그보다 오래된 버전도 읽는 설정 파일이라면 하나씩 끕니다. 오래된 버전은 `false` 값을 받지 못하고 그 설정 파일 전체를 건너뜁니다.

```json
{ "attribution": { "commit": "", "pr": "", "sessionUrl": false } }
```

커밋의 `Co-Authored-By` 줄만 끄기:

```json
{ "attribution": { "commit": "" } }
```

알아 둘 점:

- `commit`과 `pr`에 빈 문자열이 아닌 글을 넣으면 그 글이 기본 문구 대신 붙습니다.
- 둘 중 하나만 설정하면 나머지는 기본 문구가 그대로 붙습니다.
- 예전 설정인 `includeCoAuthoredBy: false`는 v2.0.62부터 `attribution`으로 대체되었고, `attribution.commit`이나 `attribution.pr`을 설정하면 무시됩니다.
- 설정 파일 위치는 훅과 같습니다: `%USERPROFILE%\.claude\settings.json`, 프로젝트의 `.claude\settings.json`, `.claude\settings.local.json`.

자세한 내용은 [Claude Code 설정 문서](https://code.claude.com/docs/en/settings-reference)의 "Git and attribution" 항목에 있습니다.
