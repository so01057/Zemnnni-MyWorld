"""앱이 띄운 프로세스(Chrome)를 앱 프로세스에 묶는다. 앱이 어떻게 끝나든(창 닫기, 작업 중 닫기, 작업 관리자의 강제 종료)
앱이 띄운 Chrome과 그 자식 프로세스가 함께 끝난다. 사람이 따로 켠 Chrome은 이 묶음에 없어 건드리지 않는다.

Windows: 프로세스를 멈춘 채(CREATE_SUSPENDED) 만들어 Job Object(JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE)에 넣은 뒤 다시
돌린다. 그래서 Chrome이 자식(GPU·렌더러 등)을 띄우기 전에 묶음에 들어가고, 자식도 같은 묶음에 들어간다. Job 핸들은 앱만
가지므로(자식에게 물려주지 않음) 앱 프로세스가 죽어 핸들이 닫히면 Windows가 묶음 안 프로세스를 모두 끝낸다.
Linux: 부모가 죽으면 SIGKILL을 받게 한다(prctl PR_SET_PDEATHSIG). 테스트용이며 손주 프로세스는 묶지 않는다.
프로필 폴더(로그인)는 지우지 않는다.
"""

from __future__ import annotations

import os
import subprocess
import sys

CREATE_SUSPENDED = 0x00000004
JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE = 0x00002000
JOB_OBJECT_EXTENDED_LIMIT_INFORMATION_CLASS = 9


def _windows_api():
    import ctypes
    from ctypes import wintypes

    class BasicLimit(ctypes.Structure):
        _fields_ = [("PerProcessUserTimeLimit", ctypes.c_int64), ("PerJobUserTimeLimit", ctypes.c_int64),
                    ("LimitFlags", wintypes.DWORD), ("MinimumWorkingSetSize", ctypes.c_size_t),
                    ("MaximumWorkingSetSize", ctypes.c_size_t), ("ActiveProcessLimit", wintypes.DWORD),
                    ("Affinity", ctypes.c_size_t), ("PriorityClass", wintypes.DWORD),
                    ("SchedulingClass", wintypes.DWORD)]

    class IoCounters(ctypes.Structure):
        _fields_ = [(name, ctypes.c_uint64) for name in ("ReadOperationCount", "WriteOperationCount",
                                                         "OtherOperationCount", "ReadTransferCount",
                                                         "WriteTransferCount", "OtherTransferCount")]

    class ExtendedLimit(ctypes.Structure):
        _fields_ = [("BasicLimitInformation", BasicLimit), ("IoInfo", IoCounters),
                    ("ProcessMemoryLimit", ctypes.c_size_t), ("JobMemoryLimit", ctypes.c_size_t),
                    ("PeakProcessMemoryUsed", ctypes.c_size_t), ("PeakJobMemoryUsed", ctypes.c_size_t)]

    kernel32 = ctypes.WinDLL("kernel32", use_last_error=True)
    ntdll = ctypes.WinDLL("ntdll")
    kernel32.CreateJobObjectW.argtypes = (ctypes.c_void_p, wintypes.LPCWSTR)
    kernel32.CreateJobObjectW.restype = wintypes.HANDLE
    kernel32.SetInformationJobObject.argtypes = (wintypes.HANDLE, ctypes.c_int, ctypes.c_void_p, wintypes.DWORD)
    kernel32.SetInformationJobObject.restype = wintypes.BOOL
    kernel32.AssignProcessToJobObject.argtypes = (wintypes.HANDLE, wintypes.HANDLE)
    kernel32.AssignProcessToJobObject.restype = wintypes.BOOL
    kernel32.TerminateJobObject.argtypes = (wintypes.HANDLE, wintypes.UINT)
    kernel32.TerminateJobObject.restype = wintypes.BOOL
    kernel32.CloseHandle.argtypes = (wintypes.HANDLE,)
    kernel32.CloseHandle.restype = wintypes.BOOL
    ntdll.NtResumeProcess.argtypes = (wintypes.HANDLE,)
    ntdll.NtResumeProcess.restype = ctypes.c_long

    def create_job():
        job = kernel32.CreateJobObjectW(None, None)
        if not job:
            raise OSError(ctypes.get_last_error(), "CreateJobObjectW")
        info = ExtendedLimit()
        info.BasicLimitInformation.LimitFlags = JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
        if not kernel32.SetInformationJobObject(job, JOB_OBJECT_EXTENDED_LIMIT_INFORMATION_CLASS,
                                                ctypes.byref(info), ctypes.sizeof(info)):
            error = ctypes.get_last_error()
            kernel32.CloseHandle(job)
            raise OSError(error, "SetInformationJobObject")
        return job

    return kernel32, ntdll, create_job


def _linux_parent_death_signal() -> None:
    import ctypes
    import signal

    libc = ctypes.CDLL(None, use_errno=True)
    pr_set_pdeathsig = 1
    libc.prctl(pr_set_pdeathsig, signal.SIGKILL, 0, 0, 0)


class OwnedProcess:
    """앱이 띄운 프로세스 하나와 그 자식들. kill()은 묶음 전체를 끝낸다."""

    def __init__(self, args: list[str]):
        self._job = None
        self._kernel32 = None
        if os.name == "nt":
            self.popen = self._start_windows(args)
        elif sys.platform.startswith("linux"):
            self.popen = subprocess.Popen(args, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                                          preexec_fn=_linux_parent_death_signal)
        else:
            self.popen = subprocess.Popen(args, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)

    def _start_windows(self, args: list[str]) -> subprocess.Popen:
        kernel32, ntdll, create_job = _windows_api()
        self._kernel32 = kernel32
        job = create_job()
        try:
            popen = subprocess.Popen(args, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                                     creationflags=CREATE_SUSPENDED)
        except BaseException:
            kernel32.CloseHandle(job)
            raise
        handle = int(popen._handle)
        try:
            if kernel32.AssignProcessToJobObject(job, handle):
                self._job = job
            else:
                kernel32.CloseHandle(job)
        finally:
            ntdll.NtResumeProcess(handle)
        return popen

    @property
    def pid(self) -> int:
        return self.popen.pid

    @property
    def bound(self) -> bool:
        """앱이 죽으면 함께 끝나게 묶였는지(Windows Job Object)."""
        return self._job is not None

    def poll(self):
        return self.popen.poll()

    def wait(self, timeout: float | None = None):
        return self.popen.wait(timeout=timeout)

    def kill(self) -> None:
        """이 프로세스와 그 자식을 모두 끝낸다. 이미 끝났으면 아무것도 하지 않는다."""
        if self._job is not None:
            self._kernel32.TerminateJobObject(self._job, 1)
        elif self.popen.poll() is None:
            self.popen.kill()
        try:
            self.popen.wait(timeout=10)
        except subprocess.TimeoutExpired:
            pass
        self.release()

    def release(self) -> None:
        """묶음 핸들을 닫는다. 아직 남은 자식이 있으면 KILL_ON_JOB_CLOSE로 함께 끝난다."""
        job, self._job = self._job, None
        if job is not None:
            self._kernel32.CloseHandle(job)
