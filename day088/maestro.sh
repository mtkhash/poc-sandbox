#!/bin/sh
# day88: Maestro を動かす（Java は brew の openjdk、Xcode は xcode-select を替えずに DEVELOPER_DIR で指す）
PATH=/opt/homebrew/opt/openjdk/bin:$PATH JAVA_HOME=/opt/homebrew/opt/openjdk DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer \
MAESTRO_DRIVER_STARTUP_TIMEOUT=240000 MAESTRO_CLI_NO_ANALYTICS=1 MAESTRO_CLI_ANALYSIS_NOTIFICATION_DISABLED=true \
exec maestro --device "${SIM:-47026C1E-6D3B-4A8E-A31A-55AF86907A9E}" "$@"
