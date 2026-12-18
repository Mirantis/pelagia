/*
Copyright 2025 Mirantis IT.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package diskdaemon

import (
	"strings"
	"testing"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"

	lcmcommon "github.com/Mirantis/pelagia/v3/pkg/common"
	lcmdiskdaemoninput "github.com/Mirantis/pelagia/v3/test/unit/inputs/disk-daemon"
)

func TestProcessLsblkInfo(t *testing.T) {
	tests := []struct {
		name           string
		lsblkOutput    string
		udevadmOutput  map[string]string
		cmdError       string
		expectedReport *lcmcommon.DiskDaemonDisksReport
		expectedLvms   map[string][]string
		expectedError  string
	}{
		{
			name:          "failed to get lsblk info",
			cmdError:      "lsblk",
			expectedError: "failed to get lsblk info: failed to execute lsblk",
		},
		{
			name:          "failed to parse lsblk info",
			lsblkOutput:   "{||}",
			expectedError: "failed to get lsblk info: unable to unmarshal lsblk output: invalid character '|' looking for beginning of object key string",
		},
		{
			name:          "emtpy output",
			lsblkOutput:   "{}",
			expectedError: "no blockdevices found for 'lsblk' output",
		},
		{
			name:          "failed to get udevadm info for some device",
			lsblkOutput:   lcmdiskdaemoninput.LsblkReportFromNode1,
			cmdError:      "udevadm",
			expectedError: "failed to prepare block info: failed to get udevadm info for device '/dev/vda1': failed to execute udevadm",
		},
		{
			name:           "node-1 disk report is ok",
			lsblkOutput:    lcmdiskdaemoninput.LsblkReportFromNode1,
			udevadmOutput:  lcmdiskdaemoninput.UdevadmReportFromNode1,
			expectedLvms:   lcmdiskdaemoninput.FoundLvmsFromNode1,
			expectedReport: lcmdiskdaemoninput.DiskInfoReportLsblkFromNode1,
		},
		{
			name:           "node-2 disk report is ok",
			lsblkOutput:    lcmdiskdaemoninput.LsblkReportFromNode2,
			udevadmOutput:  lcmdiskdaemoninput.UdevadmReportFromNode2,
			expectedLvms:   lcmdiskdaemoninput.FoundLvmsFromNode2,
			expectedReport: lcmdiskdaemoninput.DiskInfoReportLsblkFromNode2,
		},
	}

	oldCmd := runShellCmd
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runShellCmd = func(command string) (string, string, error) {
				if command == "lsblk -J -p -O" {
					if test.cmdError == "lsblk" {
						return "", "some error happened during lsblk run", errors.New("failed to execute lsblk")
					}
					return test.lsblkOutput, "", nil
				} else if strings.HasPrefix(command, "udevadm info -r --query=symlink") {
					if test.cmdError == "udevadm" {
						return "", "some error happened during udevadm run", errors.New("failed to execute udevadm")
					}
					cmdargs := strings.Split(command, " ")
					dev := cmdargs[len(cmdargs)-1]
					if output, present := test.udevadmOutput[dev]; present {
						return output, "", nil
					}
					return "", "failed to get udevadm for device", errors.Errorf("device '%s' not found", dev)
				}
				return "", "", errors.New("unknown command")
			}

			report, foundLvms, err := processLsblkInfo()
			if test.expectedError != "" {
				assert.NotNil(t, err)
				assert.Equal(t, test.expectedError, err.Error())
				assert.Nil(t, report)
			} else {
				assert.Nil(t, err)
				assert.Equal(t, test.expectedReport, report)
				assert.Equal(t, test.expectedLvms, foundLvms)
			}
		})
	}
	runShellCmd = oldCmd
}

func TestCheckLvmCached(t *testing.T) {
	tests := []struct {
		name          string
		lvmLvsOutput  string
		cmdError      string
		activationLvm bool
		foundLvms     map[string][]string
		expectedError string
	}{
		{
			name:          "failed to get lvs lvm info",
			cmdError:      "lvm lvs",
			expectedError: "failed to execute lvm lvs",
		},
		{
			name:          "failed to parse lvs info",
			lvmLvsOutput:  "{||}",
			expectedError: "unable to unmarshal lvm lvs output: invalid character '|' looking for beginning of object key string",
		},
		{
			name:          "emtpy lvm lvs output requires activation",
			lvmLvsOutput:  "{}",
			foundLvms:     lcmdiskdaemoninput.FoundLvmsFromNode1,
			activationLvm: true,
		},
		{
			name:          "failed to activate lvms",
			lvmLvsOutput:  "{}",
			foundLvms:     lcmdiskdaemoninput.FoundLvmsFromNode1,
			cmdError:      "pvscan",
			activationLvm: true,
			expectedError: "failed to cache volumes: failed to execute pvscan",
		},
		{
			name:          "lvm lvs output - activation required",
			lvmLvsOutput:  lcmdiskdaemoninput.LvmLvsReportFromNode1,
			activationLvm: true,
			foundLvms: map[string][]string{
				"/dev/mapper/new-partition": {"/dev/new-dev"},
			},
		},
		{
			name:         "lvm lvs output - no activation",
			lvmLvsOutput: lcmdiskdaemoninput.LvmLvsReportFromNode1,
			foundLvms:    lcmdiskdaemoninput.FoundLvmsFromNode1,
		},
	}

	activated := false
	oldCmd := runShellCmd
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			activated = false

			runShellCmd = func(command string) (string, string, error) {
				if command == "lvm lvs --reportformat json -o lv_dm_path" {
					if test.cmdError == "lvm lvs" {
						return "", "some error happened during lvm lvs run", errors.New("failed to execute lvm lvs")
					}
					return test.lvmLvsOutput, "", nil
				} else if strings.HasPrefix(command, "pvscan --cache /dev") {
					if !test.activationLvm {
						return "", "", errors.New("unexpected lvm activation")
					}
					activated = true
					if test.cmdError == "pvscan" {
						return "", "some error happened during pvscan run", errors.New("failed to execute pvscan")
					}
					devArg := strings.Split(command, " ")[2]
					devInList := false
					for _, disks := range test.foundLvms {
						if lcmcommon.Contains(disks, devArg) {
							devInList = true
							break
						}
					}
					if !devInList {
						return "", "unexpected device", errors.New("unexpected device wants to recache")
					}
					return "", "", nil
				}
				return "", "", errors.New("unknown command")
			}

			err := checkLvmCached(test.foundLvms)
			if test.expectedError != "" {
				assert.NotNil(t, err)
				assert.Equal(t, test.expectedError, err.Error())
			} else {
				assert.Nil(t, err)
			}
			assert.Equal(t, test.activationLvm, activated)
		})
	}
	runShellCmd = oldCmd
}

var cephVolumeLvmNode1 = map[string][]OsdVolumeLvmInfo{
	"20": {
		{
			Devices: []string{"/dev/vde"},
			LvPath:  "/dev/ceph-21312wds-sdfv-vs3f-scv3-sdfdsg23edaa/osd-block-vbsgs3a3-sdcv-casq-sd11-asd12dasczsf",
			Path:    "/dev/ceph-21312wds-sdfv-vs3f-scv3-sdfdsg23edaa/osd-block-vbsgs3a3-sdcv-casq-sd11-asd12dasczsf",
			Type:    "block",
			Tags: OsdVolumeLvmTags{
				BlockDevice: "/dev/ceph-21312wds-sdfv-vs3f-scv3-sdfdsg23edaa/osd-block-vbsgs3a3-sdcv-casq-sd11-asd12dasczsf",
				ClusterFSID: "8668f062-3faa-358a-85f3-f80fe6c1e306",
				DBDevice:    "/dev/ceph-metadata/part-1",
				OsdFSID:     "vbsgs3a3-sdcv-casq-sd11-asd12dasczsf",
			},
		},
		{
			Devices: []string{"/dev/vdd1"},
			LvPath:  "/dev/ceph-metadata/part-1",
			Path:    "/dev/ceph-metadata/part-1",
			Tags: OsdVolumeLvmTags{
				BlockDevice: "/dev/ceph-21312wds-sdfv-vs3f-scv3-sdfdsg23edaa/osd-block-vbsgs3a3-sdcv-casq-sd11-asd12dasczsf",
				ClusterFSID: "8668f062-3faa-358a-85f3-f80fe6c1e306",
				DBDevice:    "/dev/ceph-metadata/part-1",
				OsdFSID:     "vbsgs3a3-sdcv-casq-sd11-asd12dasczsf",
			},
			Type: "db",
		},
	},
	"25": {
		{
			Devices: []string{"/dev/vdf"},
			LvPath:  "/dev/ceph-2efce189-afb7-452f-bd32-c73b5017a0da/osd-block-d49fd9bf-d2dd-4c3d-824d-87f3f17ea44a",
			Path:    "/dev/ceph-2efce189-afb7-452f-bd32-c73b5017a0da/osd-block-d49fd9bf-d2dd-4c3d-824d-87f3f17ea44a",
			Tags: OsdVolumeLvmTags{
				BlockDevice: "/dev/ceph-2efce189-afb7-452f-bd32-c73b5017a0da/osd-block-d49fd9bf-d2dd-4c3d-824d-87f3f17ea44a",
				ClusterFSID: "8668f062-3faa-358a-85f3-f80fe6c1e306",
				DBDevice:    "/dev/ceph-metadata/part-2",
				OsdFSID:     "d49fd9bf-d2dd-4c3d-824d-87f3f17ea44a",
			},
			Type: "block",
		},
		{
			// check segmented lvm within one device
			Devices: []string{"/dev/vdd1", "/dev/vdd1"},
			LvPath:  "/dev/ceph-metadata/part-2",
			Path:    "/dev/ceph-metadata/part-2",
			Tags: OsdVolumeLvmTags{
				BlockDevice: "/dev/ceph-2efce189-afb7-452f-bd32-c73b5017a0da/osd-block-d49fd9bf-d2dd-4c3d-824d-87f3f17ea44a",
				ClusterFSID: "8668f062-3faa-358a-85f3-f80fe6c1e306",
				DBDevice:    "/dev/ceph-metadata/part-2",
				OsdFSID:     "d49fd9bf-d2dd-4c3d-824d-87f3f17ea44a",
			},
			Type: "db",
		},
	},
	"30": {
		{
			Devices: []string{"/dev/vdb"},
			LvPath:  "/dev/ceph-992bbd78-3d8e-4cc3-93dc-eae387309364/osd-block-f4edb5cd-fb1e-4620-9419-3f9a4fcecba5",
			Path:    "/dev/ceph-992bbd78-3d8e-4cc3-93dc-eae387309364/osd-block-f4edb5cd-fb1e-4620-9419-3f9a4fcecba5",
			Tags: OsdVolumeLvmTags{
				BlockDevice: "/dev/ceph-6e6365e0-b9ae-478b-a43c-644074506aae/osd-block-635a6fd8-dcad-4601-84a6-2150f2eef8c8",
				ClusterFSID: "8668f062-3faa-358a-85f3-f80fe6c1e306",
				DBDevice:    "/dev/vda14",
				OsdFSID:     "f4edb5cd-fb1e-4620-9419-3f9a4fcecba5",
			},
			Type: "block",
		},
		{
			Path: "/dev/vda14",
			Type: "db",
		},
	},
}

var cephVolumeLvmNode2 = map[string][]OsdVolumeLvmInfo{
	"0": {
		{
			Devices: []string{"/dev/vdb"},
			LvPath:  "/dev/ceph-cf7c8b53-27c7-4cfc-94de-6ad4c7d9f92d/osd-block-af39b794-e1c6-41c0-8997-d6b6c631b8f2",
			Path:    "/dev/ceph-cf7c8b53-27c7-4cfc-94de-6ad4c7d9f92d/osd-block-af39b794-e1c6-41c0-8997-d6b6c631b8f2",
			Tags: OsdVolumeLvmTags{
				ClusterFSID: "8668f062-3faa-358a-85f3-f80fe6c1e306",
				BlockDevice: "/dev/ceph-cf7c8b53-27c7-4cfc-94de-6ad4c7d9f92d/osd-block-af39b794-e1c6-41c0-8997-d6b6c631b8f2",
				OsdFSID:     "69481cd1-38b1-42fd-ac07-06bf4d7c0e19",
			},
			Type: "block",
		},
		{
			Devices: []string{"/dev/vdc"},
			LvPath:  "/dev/ceph-c5628abe-ae41-4c3d-bdc6-ef86c54bf78c/osd-block-69481cd1-38b1-42fd-ac07-06bf4d7c0e19",
			Path:    "/dev/ceph-c5628abe-ae41-4c3d-bdc6-ef86c54bf78c/osd-block-69481cd1-38b1-42fd-ac07-06bf4d7c0e19",
			Tags: OsdVolumeLvmTags{
				ClusterFSID: "8668f062-0lsk-358a-1gt4-f80fe6c1e306",
				OsdFSID:     "06bf4d7c-9603-41a4-b250-284ecf3ecb2f",
				BlockDevice: "/dev/ceph-c5628abe-ae41-4c3d-bdc6-ef86c54bf78c/osd-block-69481cd1-38b1-42fd-ac07-06bf4d7c0e19",
			},
			Type: "block",
		},
	},
	"2": {
		{
			Devices: []string{"/dev/vde"},
			LvPath:  "/dev/ceph-0e03d5c6-d0e9-4f04-b9af-38d15e14369f/osd-block-61869d90-2c45-4f02-b7c3-96955f41e2ca",
			Path:    "/dev/ceph-0e03d5c6-d0e9-4f04-b9af-38d15e14369f/osd-block-61869d90-2c45-4f02-b7c3-96955f41e2ca",
			Tags: OsdVolumeLvmTags{
				ClusterFSID: "8668f062-3faa-358a-85f3-f80fe6c1e306",
				OsdFSID:     "61869d90-2c45-4f02-b7c3-96955f41e2ca",
				BlockDevice: "/dev/ceph-0e03d5c6-d0e9-4f04-b9af-38d15e14369f/osd-block-61869d90-2c45-4f02-b7c3-96955f41e2ca",
			},
			Type: "block",
		},
	},
	"4": {
		{
			Devices: []string{"/dev/vdd"},
			LvPath:  "/dev/ceph-dada9f25-41b4-4c26-9a20-448ac01e1d06/osd-block-ad76cf53-5cb5-48fe-a39a-343734f5ccde",
			Path:    "/dev/ceph-dada9f25-41b4-4c26-9a20-448ac01e1d06/osd-block-ad76cf53-5cb5-48fe-a39a-343734f5ccde",
			Tags: OsdVolumeLvmTags{
				ClusterFSID: "8668f062-3faa-358a-85f3-f80fe6c1e306",
				OsdFSID:     "ad76cf53-5cb5-48fe-a39a-343734f5ccde",
				BlockDevice: "/dev/ceph-dada9f25-41b4-4c26-9a20-448ac01e1d06/osd-block-ad76cf53-5cb5-48fe-a39a-343734f5ccde",
			},
			Type: "block",
		},
	},
	"5": {
		{
			Devices: []string{"/dev/vdd"},
			LvPath:  "/dev/ceph-dada9f25-41b4-4c26-9a20-448ac01e1d06/osd-block-7d09cceb-4de0-478e-9d8d-bd09cb0c904e",
			Path:    "/dev/ceph-dada9f25-41b4-4c26-9a20-448ac01e1d06/osd-block-7d09cceb-4de0-478e-9d8d-bd09cb0c904e",
			Tags: OsdVolumeLvmTags{
				ClusterFSID: "8668f062-3faa-358a-85f3-f80fe6c1e306",
				OsdFSID:     "af39b794-e1c6-41c0-8997-d6b6c631b8f2",
				BlockDevice: "/dev/ceph-dada9f25-41b4-4c26-9a20-448ac01e1d06/osd-block-7d09cceb-4de0-478e-9d8d-bd09cb0c904e",
			},
			Type: "block",
		},
	},
}

var cephVolumeRawNode2 = map[string]OsdVolumeRawInfo{
	"3e847863-45b6-41c3-a467-ba5f88094f9c": {
		ClusterFSID: "8668f062-3faa-358a-85f3-f80fe6c1e306",
		Device:      "/dev/vdx",
		OsdID:       9,
		OsdFSID:     "3e847863-45b6-41c3-a467-ba5f88094f9c",
	},
	"ddfd94ef-070b-488a-bb86-cfd4e1c9aa6d": {
		ClusterFSID: "8668f062-3faa-358a-85f3-f80fe6c1e306",
		Device:      "/dev/vdy",
		OsdID:       7,
		OsdFSID:     "ddfd94ef-070b-488a-bb86-cfd4e1c9aa6d",
	},
	"dada9f25-41b4-45b6-a467-f80fe6c1e306": {
		ClusterFSID: "8668f062-0lsk-358a-85f3-f80fe6c1e306",
		Device:      "/dev/vdz",
		OsdID:       5,
		OsdFSID:     "dada9f25-41b4-45b6-a467-f80fe6c1e306",
	},
}

func TestCheckDisks(t *testing.T) {
	newDaemon := diskDaemon{
		nodeName: "node-1",
		data:     initDaemonData(),
	}

	tests := []struct {
		name                  string
		lsblkOutput           string
		udevadmOutput         map[string]string
		cephVolumeLvmOutput   string
		cephVolumeRawOutput   string
		lvmLvsOutput          string
		rawDisabled           bool
		disksChanged          bool
		expectedDiskReport    *lcmcommon.DiskDaemonDisksReport
		expectedCephVolumeLvm map[string][]OsdVolumeLvmInfo
		expectedCephVolumeRaw map[string]OsdVolumeRawInfo
		expectedCachedLvms    map[string][]string
		expectedError         string
		stateChanged          bool
	}{
		{
			name:                  "check failed with lsblk error",
			lsblkOutput:           "{}",
			expectedCachedLvms:    map[string][]string{},
			expectedCephVolumeLvm: map[string][]OsdVolumeLvmInfo{},
			expectedCephVolumeRaw: map[string]OsdVolumeRawInfo{},
			expectedError:         "daemon is failed to prepare block device report: no blockdevices found for 'lsblk' output",
		},
		{
			name:                  "check report created - no ceph volume report",
			lsblkOutput:           lcmdiskdaemoninput.LsblkReportFromNode1,
			udevadmOutput:         lcmdiskdaemoninput.UdevadmReportFromNode1,
			lvmLvsOutput:          "{}",
			cephVolumeLvmOutput:   "{}",
			cephVolumeRawOutput:   "{}",
			expectedDiskReport:    lcmdiskdaemoninput.DiskInfoReportLsblkFromNode1,
			expectedCachedLvms:    lcmdiskdaemoninput.FoundLvmsFromNode1,
			expectedCephVolumeLvm: map[string][]OsdVolumeLvmInfo{},
			expectedCephVolumeRaw: map[string]OsdVolumeRawInfo{},
			stateChanged:          true,
		},
		{
			name:                  "check failed to update with lvs error",
			lsblkOutput:           lcmdiskdaemoninput.LsblkReportFromNode1,
			udevadmOutput:         lcmdiskdaemoninput.UdevadmReportFromNode1,
			disksChanged:          true,
			expectedDiskReport:    &lcmcommon.DiskDaemonDisksReport{},
			expectedCachedLvms:    map[string][]string{},
			expectedCephVolumeLvm: map[string][]OsdVolumeLvmInfo{},
			expectedCephVolumeRaw: map[string]OsdVolumeRawInfo{},
			expectedError:         "daemon is failed to check cached logical volumes: unable to unmarshal lvm lvs output: unexpected end of JSON input",
		},
		{
			name:                  "check failed to update with ceph-volume lvm error",
			lsblkOutput:           lcmdiskdaemoninput.LsblkReportFromNode1,
			udevadmOutput:         lcmdiskdaemoninput.UdevadmReportFromNode1,
			lvmLvsOutput:          lcmdiskdaemoninput.LvmLvsReportFromNode1,
			expectedDiskReport:    lcmdiskdaemoninput.DiskInfoReportLsblkFromNode1,
			expectedCachedLvms:    lcmdiskdaemoninput.FoundLvmsFromNode1,
			expectedCephVolumeLvm: map[string][]OsdVolumeLvmInfo{},
			expectedCephVolumeRaw: map[string]OsdVolumeRawInfo{},
			expectedError:         "daemon is failed to prepare ceph volumes lvm info report: failed to parse output for command 'ceph-volume --log-level debug lvm list --format json': unexpected end of JSON input",
		},
		{
			name:                  "check failed to update with ceph-volume raw error",
			lsblkOutput:           lcmdiskdaemoninput.LsblkReportFromNode1,
			udevadmOutput:         lcmdiskdaemoninput.UdevadmReportFromNode1,
			lvmLvsOutput:          lcmdiskdaemoninput.LvmLvsReportFromNode1,
			cephVolumeLvmOutput:   "{}",
			expectedDiskReport:    lcmdiskdaemoninput.DiskInfoReportLsblkFromNode1,
			expectedCachedLvms:    lcmdiskdaemoninput.FoundLvmsFromNode1,
			expectedCephVolumeLvm: map[string][]OsdVolumeLvmInfo{},
			expectedCephVolumeRaw: map[string]OsdVolumeRawInfo{},
			expectedError:         "daemon is failed to prepare ceph volumes raw info report: failed to parse output for command 'ceph-volume --log-level debug raw list --format json': unexpected end of JSON input",
		},
		{
			name:                  "check has update full info no raw",
			lsblkOutput:           lcmdiskdaemoninput.LsblkReportFromNode1,
			udevadmOutput:         lcmdiskdaemoninput.UdevadmReportFromNode1,
			cephVolumeLvmOutput:   lcmdiskdaemoninput.CephVolumeLvmReportFromNode1,
			cephVolumeRawOutput:   "{}",
			lvmLvsOutput:          lcmdiskdaemoninput.LvmLvsReportFromNode1,
			expectedDiskReport:    lcmdiskdaemoninput.DiskInfoReportCephVolumeFromNode1,
			expectedCachedLvms:    lcmdiskdaemoninput.FoundLvmsFromNode1,
			expectedCephVolumeLvm: cephVolumeLvmNode1,
			expectedCephVolumeRaw: map[string]OsdVolumeRawInfo{},
			stateChanged:          true,
		},
		{
			name:                  "check has no changes",
			lsblkOutput:           lcmdiskdaemoninput.LsblkReportFromNode1,
			udevadmOutput:         lcmdiskdaemoninput.UdevadmReportFromNode1,
			cephVolumeLvmOutput:   lcmdiskdaemoninput.CephVolumeLvmReportFromNode1,
			cephVolumeRawOutput:   "{}",
			lvmLvsOutput:          lcmdiskdaemoninput.LvmLvsReportFromNode1,
			expectedDiskReport:    lcmdiskdaemoninput.DiskInfoReportCephVolumeFromNode1,
			expectedCachedLvms:    lcmdiskdaemoninput.FoundLvmsFromNode1,
			expectedCephVolumeLvm: cephVolumeLvmNode1,
			expectedCephVolumeRaw: map[string]OsdVolumeRawInfo{},
		},
		{
			name:                  "check has ceph volumes lvm changes",
			lsblkOutput:           lcmdiskdaemoninput.LsblkReportFromNode1,
			udevadmOutput:         lcmdiskdaemoninput.UdevadmReportFromNode1,
			cephVolumeLvmOutput:   "{}",
			cephVolumeRawOutput:   "{}",
			expectedDiskReport:    lcmdiskdaemoninput.DiskInfoReportLsblkFromNode1,
			expectedCachedLvms:    lcmdiskdaemoninput.FoundLvmsFromNode1,
			expectedCephVolumeLvm: map[string][]OsdVolumeLvmInfo{},
			expectedCephVolumeRaw: map[string]OsdVolumeRawInfo{},
			stateChanged:          true,
		},
		{
			name:                  "check has update full info with raw",
			lsblkOutput:           lcmdiskdaemoninput.LsblkReportFromNode2,
			udevadmOutput:         lcmdiskdaemoninput.UdevadmReportFromNode2,
			cephVolumeLvmOutput:   lcmdiskdaemoninput.CephVolumeLvmReportFromNode2,
			cephVolumeRawOutput:   lcmdiskdaemoninput.CephVolumeRawReportFromNode2,
			lvmLvsOutput:          lcmdiskdaemoninput.LvmLvsReportFromNode2,
			expectedDiskReport:    lcmdiskdaemoninput.DiskInfoReportCephVolumeFromNode2,
			expectedCachedLvms:    lcmdiskdaemoninput.FoundLvmsFromNode2,
			expectedCephVolumeLvm: cephVolumeLvmNode2,
			expectedCephVolumeRaw: cephVolumeRawNode2,
			stateChanged:          true,
		},
		{
			name:                  "check has no changes full info with raw",
			lsblkOutput:           lcmdiskdaemoninput.LsblkReportFromNode2,
			udevadmOutput:         lcmdiskdaemoninput.UdevadmReportFromNode2,
			cephVolumeLvmOutput:   lcmdiskdaemoninput.CephVolumeLvmReportFromNode2,
			cephVolumeRawOutput:   lcmdiskdaemoninput.CephVolumeRawReportFromNode2,
			lvmLvsOutput:          lcmdiskdaemoninput.LvmLvsReportFromNode2,
			expectedDiskReport:    lcmdiskdaemoninput.DiskInfoReportCephVolumeFromNode2,
			expectedCachedLvms:    lcmdiskdaemoninput.FoundLvmsFromNode2,
			expectedCephVolumeLvm: cephVolumeLvmNode2,
			expectedCephVolumeRaw: cephVolumeRawNode2,
		},
		{
			name:                  "check has ceph volumes lvm and raw changes",
			lsblkOutput:           lcmdiskdaemoninput.LsblkReportFromNode2,
			udevadmOutput:         lcmdiskdaemoninput.UdevadmReportFromNode2,
			cephVolumeLvmOutput:   "{}",
			cephVolumeRawOutput:   "{}",
			expectedDiskReport:    lcmdiskdaemoninput.DiskInfoReportLsblkFromNode2,
			expectedCachedLvms:    lcmdiskdaemoninput.FoundLvmsFromNode2,
			expectedCephVolumeLvm: map[string][]OsdVolumeLvmInfo{},
			expectedCephVolumeRaw: map[string]OsdVolumeRawInfo{},
			stateChanged:          true,
		},
		{
			name:                  "check only ceph volumes lvm",
			lsblkOutput:           lcmdiskdaemoninput.LsblkReportFromNode2,
			udevadmOutput:         lcmdiskdaemoninput.UdevadmReportFromNode2,
			rawDisabled:           true,
			cephVolumeLvmOutput:   "{}",
			expectedDiskReport:    lcmdiskdaemoninput.DiskInfoReportLsblkFromNode2,
			expectedCachedLvms:    lcmdiskdaemoninput.FoundLvmsFromNode2,
			expectedCephVolumeLvm: map[string][]OsdVolumeLvmInfo{},
			expectedCephVolumeRaw: map[string]OsdVolumeRawInfo{},
		},
	}

	oldCmd := runShellCmd
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runShellCmd = func(command string) (string, string, error) {
				if command == "lsblk -J -p -O" {
					return test.lsblkOutput, "", nil
				} else if strings.HasPrefix(command, "udevadm info -r --query=symlink") {
					cmdargs := strings.Split(command, " ")
					dev := cmdargs[len(cmdargs)-1]
					if output, present := test.udevadmOutput[dev]; present {
						return output, "", nil
					}
					return "", "failed to get udevadm for device", errors.Errorf("device '%s' not found", dev)
				} else if command == "lvm lvs --reportformat json -o lv_dm_path" {
					return test.lvmLvsOutput, "", nil
				} else if strings.HasPrefix(command, "pvscan --cache") {
					return "", "", nil
				} else if command == "ceph-volume --log-level debug lvm list --format json" {
					return test.cephVolumeLvmOutput, "", nil
				} else if command == "ceph-volume --log-level debug raw list --format json" {
					return test.cephVolumeRawOutput, "", nil
				}
				return "", "", errors.New("unknown command")
			}

			if test.disksChanged {
				newDaemon.data.runtime.knownLvms = map[string][]string{}
				newDaemon.data.runtime.disksReport = &lcmcommon.DiskDaemonDisksReport{}
			}
			newDaemon.rawDisabled = test.rawDisabled

			changed, err := newDaemon.checkDisks()
			assert.Equal(t, test.stateChanged, changed)
			if test.expectedError != "" {
				assert.Equal(t, test.expectedError, err.Error())
			}
			assert.Equal(t, test.expectedDiskReport, newDaemon.data.runtime.disksReport)
			assert.Equal(t, test.expectedCephVolumeLvm, newDaemon.data.runtime.volumesLvmReport)
			assert.Equal(t, test.expectedCephVolumeRaw, newDaemon.data.runtime.volumesRawReport)
			assert.Equal(t, test.expectedCachedLvms, newDaemon.data.runtime.knownLvms)
		})
	}
	runShellCmd = oldCmd
}
