# Test IT TMS Adapter for Golang
![Test IT](https://raw.githubusercontent.com/testit-tms/adapters-go/main/images/banner.png)

## Compatibility

| Test IT | Adapters-Go         |
|---------|---------------------|
| 5.2.5   | v0.3.5              |
| 5.3     | v0.3.5-tms-5.3      |
| 5.4     | v0.4.2-tms-5.4      |
| 5.5     | v0.6.1-tms-5.5      |
| 5.6     | v0.7.0-tms-5.6      |
| 5.7     | v1.0.0-tms-5.7      |
| 5.8     | v2.0.1-tms-5.8      |
| 6.0     | v2.0.4-tms-6.0      |
| Cloud   | v2.0.0 +            |

Note: v2 versions import should be like this:

`github.com/testit-tms/adapters-go/v2 v2.0.1-tms-5.8` # /v2 at the end of the url

1. For current versions, see the releases tab. 
2. Starting with 5.2, we have added a TMS postscript, which means that the utility is compatible with a specific enterprise version. 
3. If you are in doubt about which version to use, check with the support staff: support@testit.software or https://help.testit.software/help


## What's new in v1.0.0?

- New logic with a fix for test results loading
- Added sync-storage subprocess usage for worker synchronization on port **49152** by defailt.

### How to run v1.0+ locally?

You can change nothing, it's full compatible with previous versions of adapters for local run on all OS.

### How to run in an isolated environment?

The adapter tries to download the correct sync-storage version from GitHub. If that is not possible, prepare the sync-storage binary yourself:

1. Find the sync-storage version for your adapter release: check out the release tag and look for the `syncStorageVersion` value. You can use our [script](https://github.com/testit-tms/adapters-go/blob/main/scripts/get_sync_storage_version.sh).

2. Download the correct binary for your OS and version from our [release page](https://github.com/testit-tms/sync-storage-public/releases).

3. Place the downloaded binary at `./build/.caches/syncstorage-v0.3.3-windows_amd64.exe` in your test project (the version in the filename is an example).

4. Run your tests as usual; the adapter will pick up and run the version specified in `syncStorageVersion`.

### How to run v1.0+ with CI/CD?

For CI/CD pipelines, we recommend starting the sync-storage instance before the adapter and waiting for its completion within the same job.

You can see how we implement this [here.](https://github.com/testit-tms/adapters-go/tree/main/.github/workflows/test.yml#82)

- to get the latest version of sync-storage, please use our [script](https://github.com/testit-tms/adapters-go/tree/main/scripts/curl_last_version.sh)

- To download a specific version of sync-storage, use our [script](https://github.com/testit-tms/adapters-go/tree/main/scripts/get_sync_storage.sh) and pass the desired version number as the first parameter. Sync-storage will be downloaded as `.caches/syncstorage-linux-amd64`

1. Create an empty test run using `testit-cli` or use an existing one, and save the `testRunId`.
2. Start **sync-storage** with the correct parameters as a background process (alternatives to nohup can be used). Stream the log output to the `service.log` file:
```bash
nohup .caches/syncstorage-linux-amd64 --testRunId ${{ env.TMS_TEST_RUN_ID }} --port 49152 \
    --baseURL ${{ env.TMS_URL }} --privateToken ${{ env.TMS_PRIVATE_TOKEN }}  > service.log 2>&1 & 
```
3. Start the adapter using adapterMode=1 for the selected testRunId.
4. Wait for sync-storage to complete background jobs by calling:
```bash
curl -v http://127.0.0.1:49152/wait-completion?testRunId=${{ env.TMS_TEST_RUN_ID }} || true
```
5. You can read the sync-storage logs from the service.log file.

NOTE: It can be OK for `adapterMode=2` and automatic creation of new test-run + call for `curl -v http://127.0.0.1:49152/wait-completion || true` in the end of your running job like this:

```bash
export TMS_ADAPTER_MODE=2

eval "${{ matrix.test_command }}" || true #ignore error code

sleep 1
curl -v http://127.0.0.1:49152/wait-completion --max-time 120 || true
```


### How to use new importRealtime: false (true by default)?

You should prepare your tests for it, add `TestMain` method to each test package:

```golang

package examples

import (
	"os"
	"testing"

	tms "github.com/testit-tms/adapters-go"
)

// add this one for correct importRealtime=false behavior:

func TestMain(m *testing.M) {
	os.Exit(tms.Run(m))
}
```

You can check our Golang example here: 

https://github.com/testit-tms/go-examples/tree/main/examples

## Getting Started

### Installation

```bash
go get github.com/testit-tms/adapters-go@<necessary package version>
```

## Usage

### Configuration

| Description                                                                                                                                                                                                                                                                                                         | File property                     | Environment variable                       |
|---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|-----------------------------------|--------------------------------------------|
| Location of the TMS instance                                                                                                                                                                                                                                                                                        | url                               | TMS_URL                                    |
| API secret key [How to getting API secret key?](https://github.com/testit-tms/.github/tree/main/configuration#privatetoken)                                                                                                                                                                                         | privateToken                      | TMS_PRIVATE_TOKEN                          |
| ID of project in TMS instance [How to getting project ID?](https://github.com/testit-tms/.github/tree/main/configuration#projectid)                                                                                                                                                                                 | projectId                         | TMS_PROJECT_ID                             |
| ID of configuration in TMS instance [How to getting configuration ID?](https://github.com/testit-tms/.github/tree/main/configuration#configurationid)                                                                                                                                                               | configurationId                   | TMS_CONFIGURATION_ID                       |
| ID of the created test run in TMS instance. <br/>It's necessary for **adapterMode** 1                                                                                                                                                                                                                               | testRunId                         | TMS_TEST_RUN_ID                            |
| Parameter for specifying the name of test run in TMS instance (**It's optional**). If it is not provided, it is created automatically                                                                                                                                                                               | testRunName                       | TMS_TEST_RUN_NAME                          |
| Adapter mode. Default value - 1. The adapter supports following modes:<br>1 - in this mode, the adapter sends all results to the test run without filtering or [with filtering CLI](#run-with-filter)<br/>2 - in this mode, the adapter creates a new test run and sends results to the new test run                | adapterMode                       | TMS_ADAPTER_MODE                           |
| It enables/disables certificate validation (**It's optional**). Default value - true                                                                                                                                                                                                                                | certValidation                    | TMS_CERT_VALIDATION                        |
| Mode of automatic creation test cases (**It's optional**). Default value - false. The adapter supports following modes:<br/>true - in this mode, the adapter will create a test case linked to the created autotest (not to the updated autotest)<br/>false - in this mode, the adapter will not create a test case | automaticCreationTestCases        | TMS_AUTOMATIC_CREATION_TEST_CASES          |
| Mode of automatic updation links to test cases (**It's optional**). Default value - false. The adapter supports following modes:<br/>true - in this mode, the adapter will update links to test cases<br/>false - in this mode, the adapter will not update link to test cases                                      | automaticUpdationLinksToTestCases | TMS_AUTOMATIC_UPDATION_LINKS_TO_TEST_CASES |
| Enable debug logs (**It's optional**). Default value - false                                                                                                                                                                                                                                                        | isDebug                           | TMS_IS_DEBUG                               |
| Sync storage port (**It's optional, 49152 by default**)                                                                                                                                                                                                                                                             | syncStoragePort                   | TMS_SYNC_STORAGE_PORT                      | 
| Mode of import type selection when launching autotests (**It's optional**). Default value - true. The adapter supports following modes:<br/>true - in this mode, the adapter will create/update each autotest in real time<br/>false - in this mode, the adapter will create/update multiple autotests              | importRealtime                    | TMS_IMPORT_REALTIME                        |
| Tags for the **test run** (**It's optional**). Comma-separated string or JSON array. Empty/omitted — do not change existing tags. These are run-level tags, not autotest `@Tags`                                                                                                                                   | testRunTags                       | TMS_TEST_RUN_TAGS                          |
| Links for the **test run** (**It's optional**). JSON array of objects with `url` (required), optional `title`, `description`, `type`. Applied on create or merged early into an existing run so a CI job URL is visible while status is still In progress                                                          | testRunLinks                      | TMS_TEST_RUN_LINKS                         |

#### Test run link types

Allowed values for `type` in `testRunLinks` (default: `Related`):

| Type | Value |
|------|-------|
| Related | `Related` |
| Blocked by | `BlockedBy` |
| Defect | `Defect` |
| Issue | `Issue` |
| Requirement | `Requirement` |
| Repository | `Repository` |

Examples:

```bash
export TMS_TEST_RUN_TAGS=smoke,nightly
export TMS_TEST_RUN_LINKS='[{"url":"https://gitlab.example.com/group/project/-/jobs/12345","title":"CI Job","type":"Related"}]'
```

```json
{
  "testRunTags": ["smoke", "nightly"],
  "testRunLinks": [
    {
      "url": "https://gitlab.example.com/group/project/-/jobs/12345",
      "title": "CI Job",
      "type": "Related"
    }
  ]
}
```

- **adapterMode=2** (create run): tags/links are sent in the create request.
- **adapterMode=1** (existing run): tags/links are merged into the run at adapter startup (existing UI/API items are kept; duplicates by tag name / link URL are skipped).

#### File

Create **tms.config.json** file in the project directory:

```json
{
  "url": "URL",
  "privateToken": "USER_PRIVATE_TOKEN",
  "projectId": "PROJECT_ID",
  "configurationId": "CONFIGURATION_ID",
  "testRunId": "TEST_RUN_ID",
  "testRunName": "TEST_RUN_NAME",
  "automaticCreationTestCases": false,
  "automaticUpdationLinksToTestCases": false,
  "certValidation": true,
  "adapterMode": "1",
  "isDebug": true,
  "testRunTags": ["smoke", "nightly"],
  "testRunLinks": [
    {
      "url": "https://gitlab.example.com/group/project/-/jobs/12345",
      "title": "CI Job",
      "type": "Related"
    }
  ]
}
```

Alternatively to set TMS_CONFIG_FILE you can place your `tms.config.json` file 

to the folder with `_test.go` files you are want to work with, 

but for multifolder structure 
`TMS_CONFIG_FILE` is prefered.


### How to run

If you specified TestRunId, then just run the command:

```bash
export TMS_CONFIG_FILE=<ABSOLUTE_PATH_TO_CONFIG_FILE>
cd ci_tests
go test
```

To create and complete TestRun you can use
the [Test IT CLI](https://docs.testit.software/user-guide/integrations/cli.html):

```bash
export TMS_TOKEN=<YOUR_TOKEN>
testit \
  testrun create
  --url https://tms.testit.software \
  --project-id 5236eb3f-7c05-46f9-a609-dc0278896464 \
  --testrun-name "New test run" \
  --output tmp/output.txt

export TMS_TEST_RUN_ID=$(cat output.txt)  

export TMS_CONFIG_FILE=<ABSOLUTE_PATH_TO_CONFIG_FILE>
cd ci_tests
go test

testit testrun complete
  --url https://tms.testit.software \
  --testrun-id $(cat tmp/output.txt)
```

### Run with parallelism

Add t.Parallel() to desired test methods:

```golang
func TestFixture_success(t *testing.T) {
	t.Parallel()
	...
```

Then run with parallel option:

```bash
go test -parallel 4 ./...
```


### Run with filter
To create filter by autotests you can use the Test IT CLI (use adapterMode "1" for run with filter):

```
$ export TMS_TOKEN=<YOUR_TOKEN>
$ testit autotests_filter 
  --url https://tms.testit.software \
  --configuration-id 5236eb3f-7c05-46f9-a609-dc0278896464 \
  --testrun-id 6d4ac4b7-dd67-4805-b879-18da0b89d4a8 \
  --framework golang \
  --output tmp/filter.txt

$ export TMS_TEST_RUN_ID=6d4ac4b7-dd67-4805-b879-18da0b89d4a8
$ export TMS_ADAPTER_MODE=1

$ export TMS_CONFIG_FILE=<ABSOLUTE_PATH_TO_CONFIG_FILE>
$ go test -run "$(cat tmp/filter.txt)"
```

### Asserting usage notes

* You should use `tms.True` as asserts for correct TestResult generation, e.g.:

```
expectedValue := 4
actualValue := 5 // function call you are testing
					
tms.True(t, actualValue == expectedValue) // its be an error and failed test, cause assert with false result.
```

* You can use `tms.True` both in tms.Test and tms.Step functions 


### Metadata of autotest

Use metadata to specify information about autotest.

Description of metadata:

* `WorkItemId` - a method that links an autotest with a manual test. Receives a single globalId
* `WorkItemIds` - deprecated, use `WorkItemId` instead
* `DisplayName` - internal autotest name (used in Test IT)
* `ExternalId` - unique internal autotest ID (used in Test IT)
* `Title` - autotest name specified in the autotest card. If not specified, the name from the displayName method is used
* `Description` - autotest description specified in the autotest card
* `Labels` - labels listed in the autotest card
* `Tags` - tags listed in the autotest card
* `Links` - links listed in the autotest card ( not in the TestResult card. Additionally, there is URL validation on Link.Url and it's must be a correct URL. )
* `Layer` - test pyramid layer on the autotest card (source **Run**). Use `tms.TestLayers` constants or any custom non-empty string. Omit or leave empty to not send layer.
* `Step` - the designation of the step

Recommended layer constants (`tms.TestLayers`): `E2E`, `UI`, `API`, `Contract`, `Integration`, `Component`, `Unit`. Any other non-empty string is accepted.

```go
tms.Test(t, tms.TestMetadata{
    DisplayName: "API test",
    Layer:       tms.TestLayers.API,
}, func() { ... })

tms.Test(t, tms.TestMetadata{
    Layer: "my-custom-layer",
}, func() { ... })
```

Layer is **not** configurable via env/CLI and is independent from autotest `Tags` / test run `testRunTags`.

Description of methods:

* `tms.AddLinks` - add links to the autotest TestResult (not the autotest card, for card see `TestMetadata.Links`. Additionally, there is URL validation on Link.Url and it's must be a correct URL. ).
* `tms.AddAttachments` - add attachments to the autotest result.
* `tms.AddAtachmentsFromString` - add attachments from string to the autotest result.
* `tms.AddMessage` - add message to the autotest result.

### Examples

More examples and project there: https://github.com/testit-tms/go-examples 

#### Simple test

```go
package examples

import (
  "testing"

  "github.com/testit-tms/adapters-go"
)


func TestSteps_Success(t *testing.T) {

	// links at the autotest card
	links := []tms.Link{{
		Url:         "http://google.com",
		Title:       "Link title",
		Description: "Link description",
		LinkType:    "Requirement",
	}}

	labels := []string{"Test labels"}
	tags := []string{"Test tags"}
	parameters := map[string]interface{}{
		"param1": "value1",
	}

	tms.Test(t,
		tms.TestMetadata{
			DisplayName: "steps success",
			// Links for autotest card
			Links:      links,
			Labels:     labels,
			Tags:     	tags,
			Parameters: parameters,
			// other properties...
		},
		func() {

			// for TestResult attachment
			// tms.AddAtachments("tms.config.json")

			// add links to TestResult
			tms.AddLinks(tms.Link{
				Url:         "https://testit.software",
				Title:       "Link title",
				Description: "Link description",
				LinkType:    tms.LINKTYPE_RELATED,
			})
			// add message to TestResult
			tms.AddMessage("Test Message")

			// step declaration
			tms.Step(
				tms.StepMetadata{
					Name:        "step 1",
					Description: "step 1 description",
				},
				func() {
					tms.Step(tms.StepMetadata{
						Name:        "step 1.1",
						Description: "step 1.1 description",
					}, func() {
						tms.Step(tms.StepMetadata{}, func() {
							tms.True(t, true)
						})
						tms.True(t, true)
					})
					tms.True(t, true)
				},
			)
			tms.Step(
				tms.StepMetadata{
					Name:        "step 2",
					Description: "step 2 description",
				},
				func() {
					tms.Step(tms.StepMetadata{
						Name:        "step 2.1",
						Description: "step 2.1 description",
					}, func() {
						tms.Step(tms.StepMetadata{}, func() {
							tms.True(t, true)
						})
						tms.True(t, true)
					})
					tms.True(t, true)
				},
			)
		})
}
```

#### Parameterized test

```go
package examples

import (
  "testing"

  "github.com/testit-tms/adapters-go"
)

func TestParameters_success(t *testing.T) {
	tests := []struct {
		name           string
		parameters     map[string]interface{}
		stepName       string
		stepParameters map[string]interface{}
		expValue       bool
	}{
		{
			name: "add parameters success",
			parameters: map[string]interface{}{
				"param1": "value1",
				"param2": 15,
			},
			stepName: "step1",
			stepParameters: map[string]interface{}{
				"param1": "value1",
				"param2": 15,
			},
			expValue: true,
		},
		{
			name: "add parameters failed",
			parameters: map[string]interface{}{
				"param1": "value1",
				"param2": 15,
			},
			stepName: "step1",
			stepParameters: map[string]interface{}{
				"param1": "value1",
				"param2": 15,
			},
			expValue: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tms.Test(t, tms.TestMetadata{
				DisplayName: tt.name,
				Parameters:  tt.parameters,
			}, func() {
				tms.Step(
					tms.StepMetadata{
						Name:       tt.stepName,
						Parameters: tt.stepParameters,
					}, func() {
						tms.True(t, tt.expValue)
					})
			})
		})
	}
}
```

## Contributing

You can help to develop the project. Any contributions are **greatly appreciated**.

* If you have suggestions for adding or removing projects, feel free
  to [open an issue](https://github.com/testit-tms/adapters-go/issues/new) to discuss it, or create a direct pull
  request after you edit the *README.md* file with necessary changes.
* Make sure to check your spelling and grammar.
* Create individual PR for each suggestion.
* Read the [Code Of Conduct](https://github.com/testit-tms/adapters-go/blob/main/CODE_OF_CONDUCT.md) before posting
  your first idea as well.

## License

Distributed under the Apache-2.0 License.
See [LICENSE](https://github.com/testit-tms/adapters-go/blob/main/LICENSE.md) for more information.
