Linux host tree for the signatures contract test (the zircolite sub-tool):
one item, lin01/. Synthetic, written for this test:

lin01/var/log/audit/audit.log, audit.log.1 — auditd EXECVE records of
`whoami`, `chmod +x /tmp/.x` and `dd if=/dev/zero of=/var/log/wtmp` (the
rotation holds the last, so audit.log* rotations are read too).
lin01/var/log/syslog — a CRON and an sshd line around one Sysmon for Linux
process-creation event (`base64 -d /tmp/.p`); Zircolite reads the Sysmon
event and skips the other daemons' lines.

The zircolite stage reads this beside ../evtx/hostA (a Windows host) and
expects detections from all three log families: evtx, auditd, sysmon_linux.
