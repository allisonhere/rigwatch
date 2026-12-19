package internal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/allisonhere/rigwatch/internal/gpu"
)

func TestParseTopCPUUsageParsesAggregateAndCores(t *testing.T) {
	output := `%Cpu(s):  12.5 us,  2.5 sy,  0.0 ni,  85.0 id,  0.0 wa,  0.0 hi,  0.0 si,  0.0 st
%Cpu0  :  10.0 us,  5.0 sy,  0.0 ni,  85.0 id,  0.0 wa,  0.0 hi,  0.0 si,  0.0 st
%Cpu1  :  30.0 us, 10.0 sy,  0.0 ni,  60.0 id,  0.0 wa,  0.0 hi,  0.0 si,  0.0 st
%Cpu2  :   0.0 us,  1.0 sy,  0.0 ni,  99.0 id,  0.0 wa,  0.0 hi,  0.0 si,  0.0 st`

	aggregate, cores := parseTopCPUUsage(output)
	if aggregate != 15.0 {
		t.Fatalf("aggregate = %.1f, want 15.0", aggregate)
	}
	if len(cores) != 3 {
		t.Fatalf("cores len = %d, want 3: %#v", len(cores), cores)
	}
	if cores[0].Index != 0 || cores[0].UsagePercent != 15.0 {
		t.Fatalf("core 0 = %#v, want index 0 usage 15.0", cores[0])
	}
	if cores[1].Index != 1 || cores[1].UsagePercent != 40.0 {
		t.Fatalf("core 1 = %#v, want index 1 usage 40.0", cores[1])
	}
	if cores[2].Index != 2 || cores[2].UsagePercent != 1.0 {
		t.Fatalf("core 2 = %#v, want index 2 usage 1.0", cores[2])
	}
}

func TestParseTopCPUUsageHandlesBusyboxStyleCpuLine(t *testing.T) {
	output := `CPU: 25.0% usr 5.0% sys 0.0% nic 70.0% idle 0.0% io 0.0% irq 0.0% sirq`

	aggregate, cores := parseTopCPUUsage(output)
	if aggregate != 30.0 {
		t.Fatalf("aggregate = %.1f, want 30.0", aggregate)
	}
	if len(cores) != 0 {
		t.Fatalf("cores = %#v, want none", cores)
	}
}

func TestParseTopCPUUsageAveragesCoresWhenAggregateMissing(t *testing.T) {
	output := `%Cpu0  : 10.0 us,  0.0 sy,  0.0 ni, 90.0 id,  0.0 wa,  0.0 hi,  0.0 si,  0.0 st
%Cpu1  : 40.0 us,  0.0 sy,  0.0 ni, 60.0 id,  0.0 wa,  0.0 hi,  0.0 si,  0.0 st`

	aggregate, cores := parseTopCPUUsage(output)
	if aggregate != 25.0 {
		t.Fatalf("aggregate = %.1f, want average 25.0", aggregate)
	}
	if len(cores) != 2 {
		t.Fatalf("cores len = %d, want 2", len(cores))
	}
}

func TestNormalizeCPUCoresFillsEveryCoreSlot(t *testing.T) {
	cores := normalizeCPUCores("4", []CPUCoreInfo{
		{Index: 2, UsagePercent: 22},
		{Index: 0, UsagePercent: 10},
	})
	if len(cores) != 4 {
		t.Fatalf("cores len = %d, want 4: %#v", len(cores), cores)
	}
	for i, core := range cores {
		if core.Index != i {
			t.Fatalf("core[%d].Index = %d, want %d: %#v", i, core.Index, i, cores)
		}
	}
	if cores[0].UsagePercent != 10 || cores[1].UsagePercent != 0 || cores[2].UsagePercent != 22 || cores[3].UsagePercent != 0 {
		t.Fatalf("usage values = %#v, want missing cores allocated at 0%%", cores)
	}
}

func TestNormalizeCPUCoresKeepsReportedCoresWhenCountUnavailable(t *testing.T) {
	cores := normalizeCPUCores("", []CPUCoreInfo{{Index: 3, UsagePercent: 33}})
	if len(cores) != 1 || cores[0].Index != 3 || cores[0].UsagePercent != 33 {
		t.Fatalf("cores = %#v, want reported cores unchanged", cores)
	}
}

func TestParseThermalZonesPairsTypeAndTemp(t *testing.T) {
	output := `/sys/class/thermal/thermal_zone0/type:x86_pkg_temp
/sys/class/thermal/thermal_zone0/temp:55000
/sys/class/thermal/thermal_zone1/type:nvme
/sys/class/thermal/thermal_zone1/temp:42123`

	got := parseThermalZones(output)
	if len(got) != 2 {
		t.Fatalf("thermal zones = %#v, want 2", got)
	}
	if got[0].Name != "CPU" || got[0].Celsius != 55.0 {
		t.Fatalf("first thermal zone = %#v, want CPU 55.0C", got[0])
	}
	if got[1].Name != "nvme" || got[1].Celsius != 42.123 {
		t.Fatalf("second thermal zone = %#v, want nvme 42.123C", got[1])
	}
}

func TestParseThermalZonesFiltersDPTFManager(t *testing.T) {
	output := `/sys/class/thermal/thermal_zone0/type:INT3400 Thermal
/sys/class/thermal/thermal_zone0/temp:20000
/sys/class/thermal/thermal_zone1/type:nvme
/sys/class/thermal/thermal_zone1/temp:42123`

	got := parseThermalZones(output)
	if len(got) != 1 {
		t.Fatalf("thermal zones = %#v, want 1 (INT3400 filtered)", got)
	}
	if got[0].Name != "nvme" {
		t.Fatalf("remaining zone = %#v, want nvme", got[0])
	}
}

func TestParseNetworkDevFiltersVirtualInterfaces(t *testing.T) {
	output := `Inter-|   Receive                                                |  Transmit
 face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed
    lo: 1000 10 0 0 0 0 0 0 2000 20 0 0 0 0 0 0
  eth0: 123456 100 0 0 0 0 0 0 654321 120 0 0 0 0 0 0
 docker0: 500 1 0 0 0 0 0 0 600 2 0 0 0 0 0 0
 vethabc: 700 1 0 0 0 0 0 0 800 2 0 0 0 0 0 0`

	got := parseNetworkDev(output)
	if len(got) != 1 {
		t.Fatalf("network interfaces = %#v, want one physical interface", got)
	}
	if got[0].Name != "eth0" || got[0].RXBytes != 123456 || got[0].TXBytes != 654321 {
		t.Fatalf("network interface = %#v, want eth0 counters", got[0])
	}
}

func TestComputeNetworkRatesUsesCounterDelta(t *testing.T) {
	prev := []NetworkInfo{{Name: "eth0", RXBytes: 1000, TXBytes: 2000}}
	curr := []NetworkInfo{{Name: "eth0", RXBytes: 7000, TXBytes: 5000}}

	got := ComputeNetworkRates(prev, curr, 3)
	if len(got) != 1 {
		t.Fatalf("network rates = %#v, want one interface", got)
	}
	if got[0].RXBps != 2000 || got[0].TXBps != 1000 {
		t.Fatalf("network rates = %#v, want 2000 RX B/s and 1000 TX B/s", got[0])
	}
}

func TestParseTopProcessesSortsAndTruncatesRows(t *testing.T) {
	output := `  PID COMMAND         %CPU %MEM
 1001 postgres        42.5 12.3
 1002 verylongcommand 10.0  2.5
 1003 sshd             0.1  0.2`

	got := parseTopProcesses(output, 2)
	if len(got) != 2 {
		t.Fatalf("processes len = %d, want 2: %#v", len(got), got)
	}
	if got[0].PID != 1001 || got[0].Command != "postgres" || got[0].CPUPercent != 42.5 || got[0].MemPercent != 12.3 {
		t.Fatalf("first process = %#v, want postgres row", got[0])
	}
	if got[1].PID != 1002 || got[1].Command != "verylongcommand" {
		t.Fatalf("second process = %#v, want verylongcommand row", got[1])
	}
}

func TestParseHwmonTempsFindsCPUPackageTemp(t *testing.T) {
	output := `/sys/class/hwmon/hwmon0/name:coretemp
/sys/class/hwmon/hwmon0/temp1_label:Package id 0
/sys/class/hwmon/hwmon0/temp1_input:55000
/sys/class/hwmon/hwmon0/temp2_label:Core 0
/sys/class/hwmon/hwmon0/temp2_input:42000
/sys/class/hwmon/hwmon0/temp3_label:Core 1
/sys/class/hwmon/hwmon0/temp3_input:43000`

	got := parseHwmonTemps(output)
	if len(got) != 1 {
		t.Fatalf("hwmon temps = %#v, want 1 (CPU package)", got)
	}
	if got[0].Name != "CPU" || got[0].Celsius != 55.0 {
		t.Fatalf("first hwmon temp = %#v, want CPU 55.0C", got[0])
	}
}

func TestParseHwmonTempsReturnsEmptyWhenNoCPUSensor(t *testing.T) {
	output := `/sys/class/hwmon/hwmon0/name:nvme
/sys/class/hwmon/hwmon0/temp1_label:Composite
/sys/class/hwmon/hwmon0/temp1_input:35000`

	got := parseHwmonTemps(output)
	if len(got) != 0 {
		t.Fatalf("hwmon temps = %#v, want empty (no CPU sensor)", got)
	}
}

func TestParseLoadAvgParsesAllFields(t *testing.T) {
	got := parseLoadAvg("0.52 0.58 0.59 2/523 12345\n")
	if got.Load1 != 0.52 || got.Load5 != 0.58 || got.Load15 != 0.59 {
		t.Fatalf("load averages = %+v", got)
	}
	if got.Running != 2 || got.Total != 523 {
		t.Fatalf("running/total = %d/%d, want 2/523", got.Running, got.Total)
	}
}

func TestParseDiskStatsConvertsSectorsToBytesAndSkipsLoop(t *testing.T) {
	// fields (0-indexed): 2=name, 5=sectors read, 9=sectors written
	output := `   8       0 sda 100 0 200 50 80 0 400 30 0 0
   7       0 loop0 1 0 2 0 3 0 4 0 0 0`
	got := parseDiskStats(output)
	if len(got) != 1 {
		t.Fatalf("expected loop device skipped, got %d devices: %+v", len(got), got)
	}
	if got[0].Device != "sda" {
		t.Fatalf("device = %q", got[0].Device)
	}
	if got[0].ReadBytes != 200*512 || got[0].WriteBytes != 400*512 {
		t.Fatalf("bytes = r%d w%d, want r%d w%d", got[0].ReadBytes, got[0].WriteBytes, 200*512, 400*512)
	}
}

func TestParseFansPairsLabelAndInputAndDropsZero(t *testing.T) {
	output := `/sys/class/hwmon/hwmon2/fan1_label:CPU Fan
/sys/class/hwmon/hwmon2/fan1_input:1200
/sys/class/hwmon/hwmon2/fan2_input:0`
	got := parseFans(output)
	if len(got) != 1 {
		t.Fatalf("expected 1 active fan (zero dropped), got %d: %+v", len(got), got)
	}
	if got[0].Name != "CPU Fan" || got[0].RPM != 1200 {
		t.Fatalf("fan = %+v, want CPU Fan/1200", got[0])
	}
}

// nct6775 exposes fan*_input with no fan*_label; spinning fans should be named
// by their fanN identifier and stopped (0 RPM) headers dropped.
func TestParseFansWithoutLabelsUsesFanID(t *testing.T) {
	output := `/sys/class/hwmon/hwmon4/fan1_input:0
/sys/class/hwmon/hwmon4/fan2_input:771
/sys/class/hwmon/hwmon4/fan6_input:2209`
	got := parseFans(output)
	if len(got) != 2 {
		t.Fatalf("expected 2 spinning fans, got %d: %+v", len(got), got)
	}
	if got[0].Name != "fan2" || got[0].RPM != 771 {
		t.Fatalf("fan[0] = %+v, want fan2/771", got[0])
	}
	if got[1].Name != "fan6" || got[1].RPM != 2209 {
		t.Fatalf("fan[1] = %+v, want fan6/2209", got[1])
	}
}

// Guards the trap where a new gather command in sysinfo.go is silently rejected
// because it was never added to isAllowedCommand's allowlist.
func TestAllowlistCoversExtendedSensorCommands(t *testing.T) {
	cmds := []string{
		"cat /proc/loadavg",
		"cat /proc/diskstats",
		"env LC_ALL=C free -m | grep Mem:",
		"env LC_ALL=C free -m | grep -i Swap:",
		"env LC_ALL=C lscpu | grep -E 'Model name|CPU\\(s\\):'",
		gpu.PCIProbeCommand,
		"find -L /sys/class/hwmon -maxdepth 2 \\( -name 'fan*_input' -o -name 'fan*_label' \\) -exec grep -H . {} + 2>/dev/null || true",
		"find -L /sys/class/hwmon -maxdepth 2 \\( -name 'temp*_input' -o -name 'temp*_label' \\) -exec grep -H . {} + 2>/dev/null || true",
	}
	for _, c := range cmds {
		if !isAllowedCommand(c) {
			t.Errorf("command issued by sysinfo.go is not allowlisted: %q", c)
		}
	}
}

func TestParseTopCPUUsageKeepsOnlyLastIteration(t *testing.T) {
	// top -bn2 prints the since-boot sample first, then the live one.
	perCore := `%Cpu0  : 90.0 us,  0.0 sy,  0.0 ni, 10.0 id
%Cpu1  : 80.0 us,  0.0 sy,  0.0 ni, 20.0 id
%Cpu0  :  4.0 us,  1.0 sy,  0.0 ni, 95.0 id
%Cpu1  :  0.0 us,  0.0 sy,  0.0 ni, 100.0 id`
	aggregate, cores := parseTopCPUUsage(perCore)
	if len(cores) != 2 || cores[0].UsagePercent != 5.0 || cores[1].UsagePercent != 0 {
		t.Fatalf("cores = %#v, want last iteration only", cores)
	}
	if aggregate != 2.5 {
		t.Fatalf("aggregate = %.1f, want 2.5", aggregate)
	}

	withSummary := `%Cpu(s): 50.0 us,  0.0 sy,  0.0 ni, 50.0 id
%Cpu0  : 50.0 us,  0.0 sy,  0.0 ni, 50.0 id
%Cpu(s):  3.0 us,  0.0 sy,  0.0 ni, 97.0 id
%Cpu0  :  3.0 us,  0.0 sy,  0.0 ni, 97.0 id`
	aggregate, cores = parseTopCPUUsage(withSummary)
	if aggregate != 3.0 || len(cores) != 1 {
		t.Fatalf("aggregate=%.1f cores=%#v, want 3.0 and one core", aggregate, cores)
	}

	busybox := "CPU: 90.0% usr 0.0% sys 0.0% nic 10.0% idle\nCPU:  1.0% usr 0.0% sys 0.0% nic 99.0% idle"
	if aggregate, _ = parseTopCPUUsage(busybox); aggregate != 1.0 {
		t.Fatalf("busybox aggregate = %.1f, want 1.0", aggregate)
	}
}

func TestParseDiskStatsSkipsPartitionsAndStackedDevices(t *testing.T) {
	output := `   8       0 sda 100 0 200 50 80 0 400 30 0 0
   8       1 sda1 100 0 200 50 80 0 400 30 0 0
 259       0 nvme0n1 100 0 800 50 80 0 900 30 0 0
 259       1 nvme0n1p1 100 0 800 50 80 0 900 30 0 0
 259       2 nvme0n1p2 1 0 2 0 3 0 4 0 0 0
 179       0 mmcblk0 1 0 2 0 3 0 4 0 0 0
 179       1 mmcblk0p1 1 0 2 0 3 0 4 0 0 0
 253       0 dm-0 1 0 2 0 3 0 4 0 0 0
   9       0 md0 1 0 2 0 3 0 4 0 0 0`
	var names []string
	for _, d := range parseDiskStats(output) {
		names = append(names, d.Device)
	}
	if got := strings.Join(names, ","); got != "sda,nvme0n1,mmcblk0" {
		t.Fatalf("devices = %s, want sda,nvme0n1,mmcblk0", got)
	}
}

func TestParseDFDedupesDevicesAndSkipsLoop(t *testing.T) {
	output := `/dev/nvme0n1p2  943718400  419430400  524288000  45% /home
/dev/nvme0n1p2  943718400  419430400  524288000  45% /
/dev/loop3         57344      57344          0 100% /snap/core/123
/dev/sdb1     1932735283 1073741824  751619276  60% /mnt/my disk`
	got := parseDF(output)
	if len(got) != 2 {
		t.Fatalf("got %d disks, want 2: %+v", len(got), got)
	}
	if got[0].MountPoint != "/" || got[0].Size != "900G" || got[0].Used != "400G" || got[0].UsedBytes != 419430400*1024 {
		t.Fatalf("disk 0 = %+v, want / 900G/400G with byte counts", got[0])
	}
	if got[1].MountPoint != "/mnt/my disk" {
		t.Fatalf("mount = %q, want mount with space preserved", got[1].MountPoint)
	}
}

func TestHumanKiBMatchesDfStyle(t *testing.T) {
	cases := map[uint64]string{0: "0K", 500: "500K", 1024: "1.0M", 297000: "291M", 2097152: "2.0G", 998244352: "952G", 1572864: "1.5G",
		// Rounding up across a boundary: 9.96G and 1023.5M, as `numfmt --to=iec --round=up` prints them.
		10444800: "10G", 1048064: "1.0G"}
	for in, want := range cases {
		if got := humanKiB(in); got != want {
			t.Errorf("humanKiB(%d) = %s, want %s", in, got, want)
		}
	}
}

func TestParseCPUFreqAveragesCurrentAndTakesMax(t *testing.T) {
	out := `/sys/devices/system/cpu/cpu0/cpufreq/scaling_cur_freq:2000000
/sys/devices/system/cpu/cpu1/cpufreq/scaling_cur_freq:3000000
/sys/devices/system/cpu/cpu0/cpufreq/cpuinfo_max_freq:5000000
/sys/devices/system/cpu/cpu1/cpufreq/cpuinfo_max_freq:5100000`
	cur, max := parseCPUFreq(out)
	if cur != 2500 || max != 5100 {
		t.Fatalf("cur=%d max=%d, want 2500/5100", cur, max)
	}
}
func TestParseThermalZonesNumbersRepeatedNames(t *testing.T) {
	output := `/sys/class/thermal/thermal_zone0/type:acpitz
/sys/class/thermal/thermal_zone0/temp:56000
/sys/class/thermal/thermal_zone1/type:acpitz
/sys/class/thermal/thermal_zone1/temp:77000`
	got := parseThermalZones(output)
	if len(got) != 2 || got[0].Name != "acpitz" || got[1].Name != "acpitz 2" {
		t.Fatalf("zones = %+v, want acpitz and acpitz 2", got)
	}
}

func TestParseTopTableReadsColumnsByName(t *testing.T) {
	output := `top - 22:58:34 up 2 days,  3 users,  load average: 5.49, 4.10, 2.97
Tasks: 4893 total,   2 running
%Cpu0  :  4.0 us,  1.0 sy,  0.0 ni, 95.0 id
MiB Mem :  63425.0 total

    PID USER      PR  NI    VIRT    RES    SHR S  %CPU  %MEM     TIME+ COMMAND
2263884 allie     20   0   10.1g   3.2g  120000 S 193.3   5.2  10:11.12 Jarvis
 102146 allie     20   0    1.1g   1.0g   90000 S  32.8   1.2   1:00.00 Web Content
      1 root      20   0   20000   9000    7000 S   0.0   0.0   0:03.00 systemd`
	got := parseTopTable(output, 2)
	if len(got) != 2 {
		t.Fatalf("got %d rows, want 2 (limit): %+v", len(got), got)
	}
	if got[0].PID != 2263884 || got[0].CPUPercent != 193.3 || got[0].MemPercent != 5.2 || got[0].Command != "Jarvis" {
		t.Fatalf("row 0 = %+v", got[0])
	}
	if got[1].Command != "Web Content" {
		t.Fatalf("command = %q, want multi-word command kept", got[1].Command)
	}
	if parseTopTable("no table here", 5) != nil {
		t.Fatal("expected nil without a PID header")
	}
}

func TestDropGenericACPIZonesKeepsRealSensors(t *testing.T) {
	got := dropGenericACPIZones([]TemperatureInfo{{Name: "acpitz"}, {Name: "acpitz 2"}, {Name: "iwlwifi"}})
	if len(got) != 1 || got[0].Name != "iwlwifi" {
		t.Fatalf("got %+v, want only iwlwifi", got)
	}
}

func TestParseHwmonTempsPrefersCPUDieOverSuperIOChannels(t *testing.T) {
	// hwmon10 sorts before hwmon3, so a first-match scan hits the super-I/O
	// chip's CPU-named channels before the k10temp die sensor.
	output := `/sys/class/hwmon/hwmon3/name:k10temp
/sys/class/hwmon/hwmon3/temp1_label:Tctl
/sys/class/hwmon/hwmon3/temp1_input:43625
/sys/class/hwmon/hwmon10/name:nct6799
/sys/class/hwmon/hwmon10/temp1_label:SYSTIN
/sys/class/hwmon/hwmon10/temp1_input:31000
/sys/class/hwmon/hwmon10/temp2_label:CPUTIN
/sys/class/hwmon/hwmon10/temp2_input:34000
/sys/class/hwmon/hwmon10/temp10_label:PCH_CHIP_CPU_MAX_TEMP
/sys/class/hwmon/hwmon10/temp10_input:0
/sys/class/hwmon/hwmon10/temp12_label:PCH_CPU_TEMP
/sys/class/hwmon/hwmon10/temp12_input:0`

	got := parseHwmonTemps(output)
	if len(got) != 1 || got[0].Celsius != 43.625 {
		t.Fatalf("hwmon temps = %#v, want CPU 43.625 (Tctl)", got)
	}
}

func TestParseHwmonTempsRejectsZeroReading(t *testing.T) {
	output := `/sys/class/hwmon/hwmon1/name:nct6799
/sys/class/hwmon/hwmon1/temp10_label:PCH_CHIP_CPU_MAX_TEMP
/sys/class/hwmon/hwmon1/temp10_input:0`
	if got := parseHwmonTemps(output); len(got) != 0 {
		t.Fatalf("hwmon temps = %#v, want none for a 0 °C channel", got)
	}
}

func TestParseHwmonTempsFallsBackToBoardCPUChannel(t *testing.T) {
	output := `/sys/class/hwmon/hwmon1/name:nct6799
/sys/class/hwmon/hwmon1/temp2_label:CPUTIN
/sys/class/hwmon/hwmon1/temp2_input:34000`
	if got := parseHwmonTemps(output); len(got) != 1 || got[0].Celsius != 34 {
		t.Fatalf("hwmon temps = %#v, want CPUTIN as a last resort", got)
	}
}

func TestParseDFSkipsContainerInjectedMounts(t *testing.T) {
	output := `overlay          512000000  148897792  360321024  29% /
/dev/nvme0n1p4  1395864371  206158430 1181116006  15% /etc/hostname
/dev/nvme0n1p4  1395864371  206158430 1181116006  15% /etc/hosts
/dev/nvme0n1p4  1395864371  206158430 1181116006  15% /etc/resolv.conf`
	got := parseDF(output)
	if len(got) != 1 || got[0].Device != "overlay" || got[0].MountPoint != "/" {
		t.Fatalf("disks = %+v, want only overlay on /", got)
	}
}

// Captured from procps-ng 4.0.7, which prints the per-core rows two abreast.
func TestParseTopCPUUsageReadsCoresPrintedTwoAbreast(t *testing.T) {
	output := `%Cpu0  :  2.0 us,  0.0 sy,  0.0 ni, 98.0 id,  0.0 wa,  0.0 hi,  0.0 si,  0.0 st   %Cpu1  :  7.0 us,  3.0 sy,  0.0 ni, 90.0 id,  0.0 wa,  0.0 hi,  0.0 si,  0.0 st
%Cpu2  : 50.0 us,  0.0 sy,  0.0 ni, 50.0 id,  0.0 wa,  0.0 hi,  0.0 si,  0.0 st   %Cpu3  : 20.0 us, 10.0 sy,  0.0 ni, 70.0 id,  0.0 wa,  0.0 hi,  0.0 si,  0.0 st
MiB Mem :  56003.8 total,   5423.3 free,  43305.1 used,  10937.8 buff/cache       MiB Swap:  64202.0 total,  36458.8 free,  27743.1 used.`

	aggregate, cores := parseTopCPUUsage(output)
	want := []CPUCoreInfo{{0, 2}, {1, 10}, {2, 50}, {3, 30}}
	if len(cores) != len(want) {
		t.Fatalf("cores = %#v, want %#v", cores, want)
	}
	for i := range want {
		if cores[i] != want[i] {
			t.Errorf("core %d = %#v, want %#v", i, cores[i], want[i])
		}
	}
	if aggregate != 23 {
		t.Errorf("aggregate = %.1f, want 23.0 (mean over all four cores)", aggregate)
	}
}

// top pads to five columns, so an idle core prints "ni,100.0 id" with no space.
func TestParseTopCPUUsageKeepsFullyIdleCore(t *testing.T) {
	output := `%Cpu0  : 50.0 us,  0.0 sy,  0.0 ni, 50.0 id,  0.0 wa,  0.0 hi,  0.0 si,  0.0 st
%Cpu1  :  0.0 us,  0.0 sy,  0.0 ni,100.0 id,  0.0 wa,  0.0 hi,  0.0 si,  0.0 st`

	aggregate, cores := parseTopCPUUsage(output)
	if len(cores) != 2 || cores[1].Index != 1 || cores[1].UsagePercent != 0 {
		t.Fatalf("cores = %#v, want the idle core kept at 0%%", cores)
	}
	if aggregate != 25 {
		t.Fatalf("aggregate = %.1f, want 25.0 (idle core counted)", aggregate)
	}
}

func TestParseThermalZonesScalesSubZeroMillidegrees(t *testing.T) {
	output := `/sys/class/thermal/thermal_zone0/type:soc_thermal
/sys/class/thermal/thermal_zone0/temp:-5000`
	got := parseThermalZones(output)
	if len(got) != 1 || got[0].Celsius != -5 {
		t.Fatalf("zones = %+v, want soc_thermal at -5 °C", got)
	}
}

// localClientWithStub returns a local (no SSH) client whose PATH resolves name
// to the given sh script, so a collector can be run against canned tool output.
func localClientWithStub(t *testing.T, name, script string) *SSHClient {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	client, err := NewSSHClient(SSHHost{Name: "localhost", Hostname: "localhost", Local: true})
	if err != nil {
		t.Fatalf("NewSSHClient(localhost) returned error: %v", err)
	}
	return client
}

// printScript is an sh script that prints output verbatim.
func printScript(output string) string {
	return "cat <<'STUB_OUTPUT'\n" + output + "\nSTUB_OUTPUT"
}

// lscpu run as root on a QEMU guest: the DMI "BIOS Model name" follows the real one.
func TestGetCPUInfoIgnoresBIOSModelName(t *testing.T) {
	client := localClientWithStub(t, "lscpu", printScript(`Architecture:            x86_64
CPU(s):                  4
  On-line CPU(s) list:   0-3
Vendor ID:               GenuineIntel
  BIOS Vendor ID:        QEMU
  Model name:            Intel Xeon Processor (Skylake, IBRS)
    BIOS Model name:     pc-i440fx-7.2  CPU @ 2.0GHz
    BIOS CPU family:     1
    CPU family:          6
NUMA:
  NUMA node(s):          1
  NUMA node0 CPU(s):     0-3`))

	info, err := getCPUInfo(client, "%Cpu0  :  4.0 us,  1.0 sy,  0.0 ni, 95.0 id")
	if err != nil {
		t.Fatalf("getCPUInfo returned error: %v", err)
	}
	if info.Model != "Intel Xeon Processor (Skylake, IBRS)" || info.Count != "4" {
		t.Fatalf("model = %q count = %q, want the CPU model and 4", info.Model, info.Count)
	}
}

// An LXC guest on a ZFS dataset mounts nothing from /dev/.
func TestGetDiskInfoWithoutDevFilesystemsIsNotAnError(t *testing.T) {
	client := localClientWithStub(t, "df", printScript(`Filesystem                   1024-blocks    Used Available Capacity Mounted on
rpool/data/subvol-101-disk-0     8388608 1482752   6905856      18% /
none                                 492       4       488       1% /dev
tmpfs                           16384000       0  16384000       0% /dev/shm`))

	disks, err := getDiskInfo(client)
	if err != nil {
		t.Fatalf("getDiskInfo returned error: %v", err)
	}
	if len(disks) != 0 {
		t.Fatalf("disks = %+v, want none", disks)
	}
}

// free and lscpu translate their row labels; the stubs answer the way a zh_CN
// or fr session would unless the collector pins LC_ALL=C.
func TestCollectorsReadLabelsOnNonEnglishHosts(t *testing.T) {
	t.Setenv("LC_ALL", "")

	client := localClientWithStub(t, "free", `mem=内存： swap=交换：
if [ "$LC_ALL" = C ]; then mem=Mem: swap=Swap:; fi
echo "               total        used        free      shared  buff/cache   available"
echo "$mem          64000       16000       40000         100        8000       48000"
echo "$swap          8192        2048        6144"`)
	ram, err := getRAMInfo(client)
	if err != nil || ram.Total != 64000 || ram.Used != 16000 || ram.UsagePercent != 25 {
		t.Fatalf("ram = %+v, err = %v, want 16000/64000 MB", ram, err)
	}
	swap, err := getSwapInfo(client)
	if err != nil || swap.Total != 8192 || swap.Used != 2048 {
		t.Fatalf("swap = %+v, err = %v, want 2048/8192 MB", swap, err)
	}

	client = localClientWithStub(t, "lscpu", `count="Processeur(s) :" model="Nom de modèle :"
if [ "$LC_ALL" = C ]; then count="CPU(s):" model="Model name:"; fi
echo "$count                  8"
echo "  $model            AMD Ryzen 7 5800X 8-Core Processor"`)
	cpu, err := getCPUInfo(client, "%Cpu0  :  4.0 us,  1.0 sy,  0.0 ni, 95.0 id")
	if err != nil || cpu.Model != "AMD Ryzen 7 5800X 8-Core Processor" || cpu.Count != "8" {
		t.Fatalf("cpu = %+v, err = %v, want model and count read", cpu, err)
	}
}
