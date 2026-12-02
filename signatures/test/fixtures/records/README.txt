Go parser records for the signatures contract test (the zircolite sub-tool's
records mode), in the Go lanes' flat layout <sub-tool>/<asset>.jsonl.
Synthetic: godaemonhunter's goauditd, gosyslog and goshell run over logs
written for this test, plus one golaunchd record marking mac01 as a Mac.

web01 (Linux): execve events (chmod +x /tmp/.x, base64 -d, a SUID find,
setfacl on /etc/shadow, each with its hex-encoded PROCTITLE), a syslog with a
cron curl|sh, a sudo base64 -d and an sshd libcrypto error, and a bash
history with base64 -d | bash.
mac01 (macOS): a zsh history with osacompile -x and a removed .zsh_history.

The stage expects detections from the auditd_exec, linux_command and
linux_keyword_syslog targets on web01 and from macos_command only on mac01.
