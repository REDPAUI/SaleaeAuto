
#!/usr/bin/env python3
# 作者：junjie.liu@cygia.com
# 日期：2026-07-16
# 功能：本地监控 records.csv 文件内容变化，自动触发 start/stop_capture.py

import os
import time
import re
import subprocess
from pathlib import Path
import csv
from datetime import datetime


def read_csv(filename):
    data = []
    with open(filename, 'r', encoding='utf-8') as f:
        reader = csv.reader(f)
        for row in reader:
            # print(row)  # 每行是一个列表，如 ['张三', '25', '工程师']
            data.append(row)
    return data


# ==================== 初始化配置 ====================
SCRIPT_DIR = Path(__file__).resolve().parent
PYTHON_BIN = SCRIPT_DIR / ".venv" / "bin" / "python"
START_CAPTURE = SCRIPT_DIR / "capture" / "start_capture.py"
STOP_CAPTURE = SCRIPT_DIR / "capture" / "stop_capture.py"
RECORDS_PATH = "/Users/gdadmin/Library/Logs/Atlas/active/group1-slot8/system/records.csv"

# 确保路径存在
for path in [PYTHON_BIN, START_CAPTURE, STOP_CAPTURE]:
    if not path.exists():
        raise FileNotFoundError(f"依赖文件不存在: {path}")

start_status = {
    "testName"      : "Isopod",
    "subTestName"   : "Power_consumption_Force_OFF",
    "subSubTestName": "Measure-VBAT_Force_OFF",
    "status"        : "PASS"
}


fail_status = {
    "testName"      : "NFC",
    "subTestName"   : "PowerConsumption",
    "subSubTestName": "Measure-IBAT_NFC_discovery",
    "status"        : "FAIL"
}

# ==================== 辅助函数 ====================
def run_command(cmd):
    """执行命令并返回输出"""
    try:
        result = subprocess.run(cmd, shell=True, capture_output=True, text=True, timeout=5)
        return result.stdout.strip()
    except Exception as e:
        print(f"⚠️ 执行命令失败: {cmd}\n{e}")
        return ""

def start_capture():
    """启动采集，并实时显示 start_capture.py 的输出"""
    print("✅ 启动采集脚本...")
    process = subprocess.Popen(
        [str(PYTHON_BIN), str(START_CAPTURE)],
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,  # 合并错误输出到标准输出
        text=True,
        bufsize=1,
        universal_newlines=True
    )

    # 实时逐行输出子进程内容，保持终端同步
    for line in process.stdout:
        print(line, end='')

    process.wait()  # 等待进程结束，避免僵尸进程
    if process.returncode != 0:
        print(f"⚠️ start_capture.py : {process.returncode}")


def stop_capture():
    """停止采集，并显示 stop_capture.py 的输出"""
    print("🛑 停止采集脚本...")
    result = subprocess.run(
        [str(PYTHON_BIN), str(STOP_CAPTURE)],
        capture_output=True,
        text=True,
        timeout=10
    )
    if result.stdout:
        print("📄 stop_capture.py 输出：")
        print(result.stdout)
    if result.stderr:
        print("❌ stop_capture.py 错误：")
        print(result.stderr)
    if result.returncode != 0:
        print(f"⚠️ stop_capture.py 退出码: {result.returncode}")

def check_records_content():
    """检查 records.csv 内容，返回状态和失败类型"""
    if not Path(RECORDS_PATH).exists():
        print("等待开始测试")
        stop_capture()
        return None
    print(datetime.now().strftime("%Y年%m月%d日%H时%M分%S秒\t"),end="")
    print("正在测试中")
    records_all_list = read_csv(RECORDS_PATH)
    # print(records_all_list)
    index_attributeName = 0
    index_attributeValue = 1
    index_testName = 2
    index_subTestName = 3
    index_subSubTestName = 4
    index_test_status = 12
    for raw in records_all_list:
        if  raw[index_testName]         == start_status["testName"] and \
            raw[index_subTestName]      == start_status["subTestName"] and\
            raw[index_subSubTestName]   == start_status["subSubTestName"] and\
            raw[index_test_status]      == start_status["status"]:
            # return "testing", None
            start_capture()


        if  raw[index_testName]         == fail_status["testName"] and \
            raw[index_subTestName]      == fail_status["subTestName"] and\
            raw[index_subSubTestName]   == fail_status["subSubTestName"] and\
            raw[index_test_status]      == fail_status["status"]:
            print("\n\n⚠️抓到停止条件 -----")
            stop_capture()
            exit()
            # return "fail", None


# ==================== 主监控循环 ====================
print(f"📊 监控路径: {RECORDS_PATH}")
print("🚀 启动本地测试监控脚本... (按 Ctrl+C 退出)")

last_state = None
while True:
    print("\n\n\n")
    check_records_content()
    # print(state, fail_type)

    time.sleep(2)

