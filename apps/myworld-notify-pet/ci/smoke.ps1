# 빌드한 실행 파일을 진짜 바탕 화면에 띄워 눌러 보고 잰다. GitHub의 windows runner에서만 돌린다.
# 마우스와 Windows 설정(작업 표시줄 자동 숨김, 애니메이션)을 바꾸므로 사람이 쓰는 PC에서는 돌리지 않는다.
#   pwsh ci/smoke.ps1 -Exe <실행 파일> -Out <캡처와 결과를 남길 폴더>
param([Parameter(Mandatory)] [string] $Exe, [Parameter(Mandatory)] [string] $Out)
$ErrorActionPreference = 'Stop'
if (-not $env:GITHUB_ACTIONS) { throw 'GitHub runner에서만 돌린다' }

Add-Type -AssemblyName System.Windows.Forms, System.Drawing
Add-Type @'
using System;
using System.Runtime.InteropServices;
public struct Box { public int Left, Top, Right, Bottom; }
public struct Spot { public int X, Y; }
[StructLayout(LayoutKind.Sequential)]
public struct Bar { public int Size; public IntPtr Window; public uint Message, Edge; public Box Rect; public IntPtr Param; }
public static class Desk {
  [DllImport("user32", CharSet = CharSet.Unicode)] public static extern IntPtr FindWindow(string cls, string title);
  [DllImport("user32")] public static extern bool GetWindowRect(IntPtr w, out Box r);
  [DllImport("user32")] public static extern bool IsWindowVisible(IntPtr w);
  [DllImport("user32")] public static extern IntPtr GetForegroundWindow();
  [DllImport("user32")] public static extern IntPtr WindowFromPoint(Spot p);
  [DllImport("user32")] public static extern int GetWindowLong(IntPtr w, int i);
  [DllImport("user32")] public static extern bool SetCursorPos(int x, int y);
  [DllImport("user32")] public static extern void mouse_event(uint f, int x, int y, int d, IntPtr e);
  [DllImport("user32")] public static extern void keybd_event(byte k, byte s, uint f, IntPtr e);
  [DllImport("user32")] public static extern bool SetProcessDpiAwarenessContext(IntPtr v);
  [DllImport("user32")] public static extern bool SystemParametersInfo(uint a, uint p, IntPtr v, uint f);
  [DllImport("shell32")] public static extern IntPtr SHAppBarMessage(uint m, ref Bar b);
}
'@
[void][Desk]::SetProcessDpiAwarenessContext([IntPtr](-4))
New-Item -ItemType Directory -Force $Out | Out-Null
$failed = @()
$app = $null

function Check([string] $name, [bool] $ok) {
  Write-Host ("{0} {1}" -f ($ok ? '통과' : '실패'), $name)
  if (-not $ok) { $script:failed += $name }
}
function Wait-Until([scriptblock] $that, [double] $seconds = 4) {
  $end = [DateTime]::Now.AddSeconds($seconds)
  while ([DateTime]::Now -lt $end) { if (& $that) { return $true }; Settle 0.05 }
  return [bool](& $that)
}
# 이 스크립트의 창도 메시지를 받아야 하므로 그냥 자지 않는다
function Settle([double] $seconds) {
  $end = [DateTime]::Now.AddSeconds($seconds)
  do { [System.Windows.Forms.Application]::DoEvents(); Start-Sleep -Milliseconds 10 } while ([DateTime]::Now -lt $end)
}
function Rect([IntPtr] $w) { $r = New-Object Box; [void][Desk]::GetWindowRect($w, [ref] $r); $r }
function Pet { [Desk]::FindWindow('MyworldNotifyPet', '알림 캐릭터') }
function Bubble { [Desk]::FindWindow('MyworldNotifyPet', 'MyworldNotifyPetBubble') }
function Panel { [Desk]::FindWindow('MyworldNotifyPetPanel', '알림') }
function Shown([IntPtr] $w) { [Desk]::IsWindowVisible($w) }
function Start-Pet([string[]] $arguments) {
  $more = if ($arguments) { @{ ArgumentList = $arguments } } else { @{} }
  $script:app = Start-Process $Exe -PassThru @more
  if (-not (Wait-Until { (Pet) -ne [IntPtr]::Zero })) { throw '캐릭터 창이 뜨지 않았다' }
  Settle 0.5
}
function Stop-Pet { if ($script:app -and -not $script:app.HasExited) { $script:app.Kill(); $script:app.WaitForExit() } }
function Mouse([int] $flag) { [Desk]::mouse_event($flag, 0, 0, 0, [IntPtr]::Zero); Settle 0.1 }
function Click([int] $x, [int] $y) { [void][Desk]::SetCursorPos($x, $y); Settle 0.1; Mouse 2; Mouse 4 }
function Key([byte] $k) { [Desk]::keybd_event($k, 0, 0, [IntPtr]::Zero); [Desk]::keybd_event($k, 0, 2, [IntPtr]::Zero); Settle 0.25 }
function Key-AltF4 {
  [Desk]::keybd_event(0x12, 0, 0, [IntPtr]::Zero); Key 0x73
  [Desk]::keybd_event(0x12, 0, 2, [IntPtr]::Zero); Settle 0.25
}
function Owner([int] $x, [int] $y) { $p = New-Object Spot; $p.X = $x; $p.Y = $y; [Desk]::WindowFromPoint($p) }
function Shot([string] $name, [int] $x, [int] $y, [int] $w, [int] $h) {
  $image = [System.Drawing.Bitmap]::new($w, $h)
  $g = [System.Drawing.Graphics]::FromImage($image)
  $g.CopyFromScreen($x, $y, 0, 0, $image.Size)
  $g.Dispose(); $image.Save((Join-Path $Out "$name.png")); $image.Dispose()
}
function Film([string] $name, [int] $frames, [int] $x, [int] $y, [int] $w, [int] $h) {
  for ($i = 0; $i -lt $frames; $i++) { Shot ('{0}-{1:d3}' -f $name, $i) $x $y $w $h; Settle 0.08 }
}
function Set-AutoHide([bool] $on) {
  $bar = New-Object Bar
  $bar.Size = [Runtime.InteropServices.Marshal]::SizeOf($bar)
  $bar.Window = $tray; $bar.Param = [IntPtr]([int] $on)
  [void][Desk]::SHAppBarMessage(10, [ref] $bar)
}
function Set-Animation([bool] $on) { [void][Desk]::SystemParametersInfo(0x1043, 0, [IntPtr]([int] $on), 2) }

$tray = [Desk]::FindWindow('Shell_TrayWnd', $null)
$screen = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
Write-Host "화면 $($screen.Width)x$($screen.Height), 작업 표시줄 $((Rect $tray).Top)"

# 캡처에 다른 것이 찍히지 않게 빈 창을 깐다. 최대화한 보통 창이라 전체 화면으로 보지 않는다
$blank = [System.Windows.Forms.Form]@{ Text = 'blank'; BackColor = 'LightSteelBlue'; WindowState = 'Maximized' }
$blank.Show(); $blank.Activate(); Settle 1
Set-Animation $true

try {
  $front = [Desk]::GetForegroundWindow()
  Start-Pet '--only', 'walk', '--place', '0.5', '--first-notice', '5'
  $pet = Pet
  $floor = (Rect $tray).Top
  $a = Rect $pet
  $side = $a.Right - $a.Left
  Check '작업 표시줄 윗변에 서 있다' ($a.Bottom -eq $floor)
  Check '켜도 쓰던 창이 앞에 그대로 있다' ([Desk]::GetForegroundWindow() -eq $front)
  $style = [Desk]::GetWindowLong($pet, -20)
  Check 'Alt+Tab에 나오지 않고 포커스를 받지 않는 창이다' (($style -band 0x08000080) -eq 0x08000080)
  $bodyX = $a.Left + $side / 2; $bodyY = $a.Bottom - $side * 0.35
  Check '몸을 누르면 캐릭터가 받는다' ((Owner $bodyX $bodyY) -eq $pet)
  Check '빈 곳을 누르면 뒤 창이 받는다' ((Owner ($a.Left + 2) ($a.Top + 2)) -eq $blank.Handle)
  $left = [Math]::Max(0, $a.Left - 200)
  Film 'walk' 24 $left ($floor - 220) 480 260
  Check '걷는다' ((Rect $pet).Left -ne $a.Left)

  Check '알림이 오면 말풍선이 뜬다' (Wait-Until { Shown (Bubble) } 8)
  $at = Rect $pet
  Film 'bubble' 16 $left ($floor - 220) 480 260
  Check '말풍선이 떠 있는 동안 걷지 않는다' ((Rect $pet).Left -eq $at.Left)
  Check '말풍선이 떠도 쓰던 창이 앞에 있다' ([Desk]::GetForegroundWindow() -eq $front)
  Check '말풍선은 6초 뒤에 닫힌다' (Wait-Until { -not (Shown (Bubble)) } 7)

  $a = Rect $pet
  Click ($a.Left + $side / 2) ($a.Bottom - $side * 0.35)
  Check '왼쪽 단추로 목록이 뜬다' (Wait-Until { Shown (Panel) })
  $p = Rect (Panel)
  Settle 0.3
  Shot 'list' ([Math]::Max(0, $p.Left - 20)) ([Math]::Max(0, $p.Top - 20)) 400 ($floor + 40 - [Math]::Max(0, $p.Top - 20))
  Key 27
  Check 'Escape로 닫힌다' (-not (Shown (Panel)))
  Check '닫으면 쓰던 창으로 돌아간다' ([Desk]::GetForegroundWindow() -eq $front)
  $a = Rect $pet
  Click ($a.Left + $side / 2) ($a.Bottom - $side * 0.35)
  # 목록이 앞에 있을 때만 누른다. 아니면 빈 창이 닫힌다
  $ready = Wait-Until { (Shown (Panel)) -and [Desk]::GetForegroundWindow() -eq (Panel) }
  if ($ready) { Key-AltF4 }
  Check 'Alt+F4로 목록이 닫힌다' ($ready -and (Wait-Until { -not (Shown (Panel)) }))
  Check 'Alt+F4로 닫아도 쓰던 창으로 돌아간다' ([Desk]::GetForegroundWindow() -eq $front)
  $a = Rect $pet
  Click ($a.Left + $side / 2) ($a.Bottom - $side * 0.35)
  Check 'Alt+F4 뒤에도 목록이 다시 열린다' (Wait-Until { Shown (Panel) })
  Click 60 120
  Check '바깥을 누르면 닫힌다' (Wait-Until { -not (Shown (Panel)) })

  $a = Rect $pet
  $x = $a.Left + $side / 2; $y = $a.Bottom - $side * 0.35
  $left = [Math]::Max(0, $a.Left - 160)
  [void][Desk]::SetCursorPos($x, $y); Settle 0.1; Mouse 2
  for ($i = 1; $i -le 12; $i++) {
    [void][Desk]::SetCursorPos($x + $i * 6, $y - $i * 14); Settle 0.03
    Shot ('drag-{0:d3}' -f $i) $left ($floor - 260) 480 300
  }
  $held = Rect $pet
  Check '집으면 마우스를 따라온다' ($held.Bottom -eq $a.Bottom - 168)
  Mouse 4
  for ($i = 13; $i -le 24; $i++) { Shot ('drag-{0:d3}' -f $i) $left ($floor - 260) 480 300; Settle 0.03 }
  Check '놓으면 바닥으로 떨어진다' (Wait-Until { (Rect $pet).Bottom -eq $floor })
  Check '끌어도 목록이 열리지 않는다' (-not (Shown (Panel)))

  $again = Start-Process $Exe -PassThru
  Check '두 번 켜도 하나만 돈다' ($again.WaitForExit(5000))

  $full = [System.Windows.Forms.Form]@{ FormBorderStyle = 'None'; StartPosition = 'Manual'; Bounds = $screen; BackColor = 'Black' }
  $full.Show(); $full.Activate()
  Check '전체 화면이면 숨는다' (Wait-Until { -not (Shown $pet) })
  $full.Close()
  Check '전체 화면이 끝나면 다시 나온다' (Wait-Until { Shown $pet })

  Set-AutoHide $true
  $blank.Activate(); [void][Desk]::SetCursorPos(200, 200)
  Check '작업 표시줄이 숨으면 화면 아래로 내려간다' (Wait-Until { (Rect $pet).Bottom -ge $screen.Bottom - 4 } 6)
  Set-AutoHide $false
  Check '작업 표시줄이 돌아오면 그 위로 올라온다' (Wait-Until { (Rect $pet).Bottom -eq $floor } 6)

  # 끌어 놓은 뒤에는 10초까지 서 있는다. 걷는 것을 보고 꺼야 멈춘 것을 안다
  $a = Rect $pet
  Check '애니메이션을 끄기 전에 걷고 있다' (Wait-Until { (Rect $pet).Left -ne $a.Left } 12)
  Set-Animation $false
  Settle 1.5
  $a = Rect $pet; Settle 1.5
  Check '애니메이션을 끄면 걷지 않는다' ((Rect $pet).Left -eq $a.Left)
  Set-Animation $true

  Check '네트워크를 쓰지 않는다' (-not (Get-NetTCPConnection -OwningProcess $app.Id -ErrorAction SilentlyContinue))
  # 강제가 아닌 taskkill은 창에 WM_CLOSE를 보낸다. 아래에서 다시 켜지는지도 함께 본다
  & taskkill.exe /PID $app.Id | Out-Null
  Check '창을 닫으라고 하면 앱이 끝난다' ($app.WaitForExit(4000))
  Stop-Pet

  # 인자 없이 켜면 고른 것을 적는다. 메뉴는 키보드로 고른다
  $saved = Join-Path $env:APPDATA 'myworld-notify-pet/settings.txt'
  Start-Pet
  $a = Rect (Pet)
  $menu = {
    $r = Rect (Pet)
    [void][Desk]::SetCursorPos($r.Left + $side / 2, $r.Bottom - $side * 0.35); Settle 0.1; Mouse 8; Mouse 16
    Wait-Until { Shown ([Desk]::FindWindow('#32768', $null)) }
  }
  Check '오른쪽 단추로 메뉴가 뜬다' (& $menu)
  Settle 0.3
  Shot 'menu' ([Math]::Max(0, $a.Left - 100)) ($floor - 260) 480 300
  Key 40; Key 39; Key 40; Key 13
  Check '메뉴에서 고른 캐릭터를 적는다' (Wait-Until { (Test-Path $saved) -and (Get-Content $saved) -contains 'character=bell' })
  Check '메뉴가 닫히면 쓰던 창이 앞에 있다' ([Desk]::GetForegroundWindow() -eq $blank.Handle)
  [void](& $menu)
  Key 38; Key 13
  Check '끝내기로 꺼진다' ($app.WaitForExit(4000))

  foreach ($who in 'bell', 'bird') {
    Start-Pet '--only', 'walk', '--character', $who, '--place', '0.5', '--first-notice', '1.5'
    Film $who 30 $left ($floor - 220) 480 260
    Stop-Pet
  }

  # 가벼움. CPU 시간은 이 프로세스가 쓴 것만 세고, 코어 하나를 100%로 본다.
  # Windows는 CPU 시간을 약 15.6ms씩 센다. 12초만 재면 한 칸이 0.13%라 졸기는 60초를 잰다
  $lines = @('| 동작 | CPU(코어 하나 기준) | 메모리(private) | 메모리(working set) |', '|---|---|---|---|')
  foreach ($mode in @(@('walk', '걷기', 1.0, 20), @('doze', '졸기', 0.2, 60), @('hidden', '숨김', 0.2, 8))) {
    Start-Pet '--only', $mode[0]
    Settle 1
    $from = (Rect (Pet)).Left
    $app.Refresh(); $cpu = $app.TotalProcessorTime.TotalMilliseconds; $clock = [Diagnostics.Stopwatch]::StartNew()
    Start-Sleep -Seconds $mode[3]
    $app.Refresh()
    $percent = ($app.TotalProcessorTime.TotalMilliseconds - $cpu) / $clock.Elapsed.TotalMilliseconds * 100
    $private = $app.PrivateMemorySize64 / 1MB; $working = $app.WorkingSet64 / 1MB
    $lines += '| {0} | {1:n2}% | {2:n1}MB | {3:n1}MB |' -f $mode[1], $percent, $private, $working
    Check "$($mode[1]) CPU $($mode[2])% 아래" ($percent -lt $mode[2])
    Check "$($mode[1]) 메모리 50MB 아래" ([Math]::Max($private, $working) -lt 50)
    if ($mode[0] -eq 'walk') { Check '재는 동안 걸었다' ((Rect (Pet)).Left -ne $from) }
    Stop-Pet
  }
  $size = (Get-Item $Exe).Length / 1MB
  $lines += '', ('실행 파일 {0:n2}MB' -f $size)
  Check '실행 파일 20MB 아래' ($size -lt 20)
  $lines | Tee-Object (Join-Path $Out 'measure.md') | Out-File -Append $env:GITHUB_STEP_SUMMARY
  $lines | Write-Host
} finally {
  Stop-Pet
  Set-AutoHide $false
  Set-Animation $true
  $blank.Close()
}
if ($failed) { throw "실패 $($failed.Count)개: $($failed -join ', ')" }
