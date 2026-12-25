# 4x-ui v1.2.4

The CLI update now replaces the menu file by renaming a verified copy in the same directory. A Bash session that opened the previous script can finish reading it. This fixes the stray final fi seen after upgrading from v1.2.2 to v1.2.3 with the menu still running. The installer, updater, menu updater and local upgrade use the same replacement logic. Run bash tests/menu-update.sh to test this without touching the installed panel.

Menu 10 and x-ui settings skip public IP requests when a certificate domain is available. Both settings queries have time limits. After an interactive update the CLI opens a fresh menu.

The Go application, runtime settings and Linux build workflow are unchanged. For an existing installation, starting a fresh x-ui process clears the stale session when the installed file passes bash -n. Do not remove the last fi from the script.
