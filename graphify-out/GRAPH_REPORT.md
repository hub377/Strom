# Graph Report - strom  (2026-12-05)

## Corpus Check
- 353 files · ~640,306 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 8 file(s) not represented in the graph (top: (none) 5, .pbxproj 1, .xcworkspacedata 1)

## Summary
- 6356 nodes · 22011 edges · 259 communities (187 shown, 72 thin omitted)
- Extraction: 81% EXTRACTED · 19% INFERRED · 0% AMBIGUOUS · INFERRED: 4245 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `106f416f`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- main.go
- main
- API
- net/http.Request
- testing.T
- mind.js
- newFixture
- go_pkg_errors
- go_pkg_strings
- newFix
- AppDelegate
- .GetSettings
- chat.js
- Proposal
- job
- Usage
- badRequest
- String
- app.js
- Entry
- smoke.py
- mac-check.sh
- passageStore
- mind/chat.go
- Visible
- tools.go
- Node
- main
- run
- finder/xattr_darwin.go
- Service
- frame
- Strom user guide
- newRulesFix
- NativeChrome
- os.FileInfo
- FileMeta
- StromWebView
- ExtractPDFBytes
- NewService
- mcp_filter.go
- Fold
- invalidate
- session
- Platform
- extract_office.go
- toast
- mustSettings
- NativeExtractBridge
- QuickLookController
- v08_test.go
- thumbs_test.go
- docs_screenshots.py
- a11y
- dirPoller
- Service
- sortedKeys
- StromNotifier
- attach
- .actionsRun
- syncTree
- context.Context
- onPane
- tools.js
- ollama_launch_test.go
- GardenDigest
- 17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility
- Updates
- onJobEvent
- Gardener
- .nowMs
- net/url.Values
- bindPane
- h
- workspaces.go
- displayName
- treedata.js
- tags.go
- look.test.js
- Strom
- native.js
- bplist.go
- watch_test.go
- extractWith
- time.Time
- main
- privacy_test.go
- MovePathCtl
- pilot.test.js
- pilot.js
- draw
- 19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native
- ContinuityImporter
- nativeBridge
- openUsage
- openRules
- FileKeys
- Read
- JobView
- main
- tree.js
- Strom — Explorer-style file manager for macOS
- favorites.go
- api
- ai/settings.go
- privacy.go
- Changelog
- Runner
- Mind
- f_syncguard.go
- fmtSize
- icon
- treecam.js
- archIndex
- Cocoa
- RegisterExtension
- metaData
- TrashResult
- self_contained
- TestReadGateEverySiteDataless
- PullRegistry
- ProcessGroup
- rename_mask.go
- spotlight_test.go
- rulesEngine
- nonTestAPI
- Privacy
- MovePath
- Building and releasing Strom
- mcpProc
- cmpItem
- Prefs
- FakeOllama
- openRowMenu
- previewEntry
- createPage
- build
- fakeFS
- Pilot
- log.Logger
- NewTest
- archive.go
- setDropTarget
- animTo
- newChatFix
- ParsePlist
- kaDecoder
- Settings
- 9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation
- Mind
- iapi
- LogWriter
- Strom — reimplementation plan after the 1.1.2 review
- time.Duration
- Strom privacy statement
- El
- 20. v1.1 — Chat with your files (grounded answers with sources)
- Overview
- mcp/schema.go
- meta_exif.go
- .next
- Contributing to Strom
- openRename
- Experimental features
- ParseBookmark
- 10. Automation
- os.File
- finder/xattr_linux.go
- theme.js
- live.js
- treeview.js
- safeSave
- navigate
- .add
- pathGate
- CopyControl
- Segment
- watchIdle
- .__init__
- run
- Dirs
- 10. v0.4 — "Polish & robustness"
- fakeOps
- usageResult
- watchHub
- 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules
- Security policy
- TestLocaleHelpers
- parseMtree
- LoadPolicy
- openConnect
- xmlValue
- makeBigDir
- Agents (MCP)
- StromDev
- stromFSEvents
- redirectTransport
- .undo
- entrySorter
- usage-check.sh
- diag.js
- ChainError
- friendlyErr
- go_pkg_time
- WriteError
- readError
- UnreadableError
- abortError
- TargetExistsError
- .mkdirB
- fetch-sparkle.sh
- homebrew-cask.sh
- install-cli.sh
- strom
- README.md

## God Nodes (most connected - your core abstractions)
1. `API` - 301 edges
2. `main()` - 182 edges
3. `writeJSON()` - 125 edges
4. `newFixture()` - 119 edges
5. `fail()` - 103 edges
6. `AppDelegate` - 88 edges
7. `badRequest()` - 78 edges
8. `newFix()` - 77 edges
9. `h()` - 76 edges
10. `wait_fn()` - 67 edges

## Surprising Connections (you probably didn't know these)
- `15.6 As built / review notes (v0.6.0)` --references--> `refresh()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `9.2 Archive virtual paths` --references--> `Entry`  [INFERRED]
  docs/DESIGN.md → internal/fsapi/entry.go
- `9.7 Frontend module split and hook interface (v0.3)` --references--> `actionsFor()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `15.3 macOS integration` --references--> `recentServers()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `1. Architecture decisions (AD)` --references--> `Privacy`  [INFERRED]
  docs/PLAN.md → internal/ai/privacy.go

## Import Cycles
- 2-file cycle: `internal/fsapi/p1_canary_test.go -> internal/mcp/mcp_test.go -> internal/fsapi/p1_canary_test.go`

## Communities (259 total, 72 thin omitted)

### Community 0 - "main.go"
Cohesion: 0.08
Nodes (12): brResult, bxBR, ckResult, cmpReq, diagReq, pathResp, setResp, fullDiskAccess() (+4 more)

### Community 1 - "main"
Cohesion: 0.03
Nodes (79): main(), close_extra_tabs(), cmd(), finder_route(), focus_list(), _icons_view(), mind_reload(), mind_status() (+71 more)

### Community 2 - "API"
Cohesion: 0.04
Nodes (26): agentPackEntry, API, finderState, Options, Pin, pinsDoc, pinsResp, SysRunner (+18 more)

### Community 3 - "net/http.Request"
Cohesion: 0.09
Nodes (23): allow(), init(), decode(), decodeLimit(), fail(), method(), writeErr(), writeJSON() (+15 more)

### Community 4 - "testing.T"
Cohesion: 0.03
Nodes (128): bxActions, bxRun, bxSSE, claudeResp, mcpFixture, TestStopExternalNeverKillsByNameB11(), parseExtList(), readActionHeader() (+120 more)

### Community 5 - "mind.js"
Cohesion: 0.07
Nodes (100): 20.9 Frontend as built (1.1, web UI), addToClaudeDesktop(), aiOf(), aiSettings(), applyBarFilter(), applyPull(), ask(), askSpec() (+92 more)

### Community 6 - "newFixture"
Cohesion: 0.04
Nodes (105): arcEnt, errResp, fakeOllama(), TestAIAppleBridgeRoutes(), TestAIGardenRouteAndMCPPolicy(), TestAIModelsAndPullRoutes(), TestAIOllamaStartStopRoutes(), TestAIPrivacyAndLogRoutes() (+97 more)

### Community 7 - "go_pkg_errors"
Cohesion: 0.14
Nodes (31): ArchivedObject, MutableData, UUIDBytes, createReq, httpError, License, opResp, opResult (+23 more)

### Community 8 - "go_pkg_strings"
Cohesion: 0.15
Nodes (20): jsonMember, linkReq, detectIndent(), insertMember(), lineDiff(), marshalIndented(), mergeClaudeConfig(), objectMembers() (+12 more)

### Community 9 - "newFix"
Cohesion: 0.04
Nodes (86): chatModelsWith(), TestChatSuggestionsGenericThenLearned(), TestEmptyResultExplanations(), TestFileNameTargeting(), TestOnDemandBoundedAndPrivacy(), TestOnDemandIndexOutsideWatchedFolders(), chatFixAt(), TestChatExtractiveAndFallbacks() (+78 more)

### Community 10 - "AppDelegate"
Cohesion: 0.06
Nodes (4): AppDelegate, .appVersion, .logPath, Info

### Community 11 - ".GetSettings"
Cohesion: 0.06
Nodes (14): decayWeight(), nameHash(), underAny(), equalStrings(), hashRegular(), stampFor(), TestM_NoHashOfPlaceholdersOrLinks(), ignored() (+6 more)

### Community 12 - "chat.js"
Cohesion: 0.08
Nodes (82): actionsEl(), agentsRows(), answerPlain(), ask(), attachLabelOf(), attachPaths(), attachScope(), attachSelection() (+74 more)

### Community 13 - "Proposal"
Cohesion: 0.04
Nodes (35): plural(), validScope(), cloneProposal(), newAgg(), PrivacyLabel(), IsAgentSource(), outProposal(), SourceLabel() (+27 more)

### Community 14 - "job"
Cohesion: 0.05
Nodes (52): brItem, job, JobCounts, jobDecision, jobManager, JobResult, jobUndo, movePair (+44 more)

### Community 15 - "Usage"
Cohesion: 0.05
Nodes (26): Anthropic, Apple, AppleBridge, AppleRequest, AppleResult, autoOllama, ChatMsg, ChatRequest (+18 more)

### Community 16 - "badRequest"
Cohesion: 0.09
Nodes (25): 19.13 Mind core as built (internal/mind, internal/fsapi/mind_api.go), jobReq, mindOps, OpObserver, replaceResult, badRequest(), decodeBulk(), New() (+17 more)

### Community 17 - "String"
Cohesion: 0.10
Nodes (29): AppIntents, AddTagsWithStromIntent, CompressFilesWithStromIntent, CopyFilesWithStromIntent, ExtractArchiveWithStromIntent, FindFilesWithStromIntent, GetCurrentFolderInStromIntent, GetSelectedFilesInStromIntent (+21 more)

### Community 18 - "app.js"
Cohesion: 0.05
Nodes (75): applyIconSize(), applySettings(), applyThumb(), buildNav(), closeInfo(), closeMenu(), closeMenus(), closeSub() (+67 more)

### Community 19 - "Entry"
Cohesion: 0.06
Nodes (45): branchEntry, Entry, FinderSavedSearch, infoResp, listResp, SmartFolder, smartMatcher, smartResp (+37 more)

### Community 20 - "smoke.py"
Cohesion: 0.05
Nodes (24): serve(), main(), notes_html(), main(), report(), base_config(), check(), check() (+16 more)

### Community 21 - "mac-check.sh"
Cohesion: 0.07
Nodes (51): die(), say(), build-strom.sh script, bad(), ok(), check.sh script, skip(), step() (+43 more)

### Community 22 - "passageStore"
Cohesion: 0.05
Nodes (36): bxFix, bm25Tokens(), NewBM25(), sortHits(), TestBM25(), TestChunkSegments(), TestVectorsFileFormat(), ChunkSegments() (+28 more)

### Community 23 - "mind/chat.go"
Cohesion: 0.10
Nodes (35): 20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp), 21.7 Window (web/static), Chat history, Index, MCP tools (15 tools now; the two new ones are listed after `strom_open`), Native PDF bridge (for the Swift shell; mirrors the Apple bridge), `POST /api/mind/chat`, `POST /api/mind/passages` (+27 more)

### Community 24 - "Visible"
Cohesion: 0.06
Nodes (21): 21.4 Agent boundary (internal/fsapi/mcp_filter.go, mind_api.go, internal/mcp), chatBody, ctxRank(), round3(), typeRank(), cosineQ(), ChatScope, round4() (+13 more)

### Community 25 - "tools.go"
Cohesion: 0.07
Nodes (48): isMissingRoute(), isNotFound(), withIdempotencyKey(), Main(), startSession(), TestHTTPBackendErrors(), resourceErr(), resourceURI() (+40 more)

### Community 26 - "Node"
Cohesion: 0.06
Nodes (24): containsFold(), cloneEvidence(), cloneNode(), nameOf(), aliasKey(), edgeKey(), srcRank(), symmetric() (+16 more)

### Community 28 - "main"
Cohesion: 0.17
Nodes (20): main(), archive(), close_tree(), clusters(), context_menu(), dual(), end_dual(), icons() (+12 more)

### Community 29 - "run"
Cohesion: 0.11
Nodes (54): 19.16 Frontend as built (v1.0, web UI), afterMutation(), afterUndo(), cancelRename(), cloudAction(), commitRename(), compressSelection(), computeFolderSizes() (+46 more)

### Community 30 - "finder/xattr_darwin.go"
Cohesion: 0.70
Nodes (4): getxattr(), mapXattrErr(), removexattr(), setxattr()

### Community 31 - "Service"
Cohesion: 0.05
Nodes (30): AskQuery, AskVocabulary, Hardware, Meta, StaticProbe, step, SystemProbe, TierInfo (+22 more)

### Community 32 - "frame"
Cohesion: 0.17
Nodes (19): applyShape(), content(), depth(), flyBy(), frame(), inView(), L(), lim() (+11 more)

### Community 33 - "Strom user guide"
Cohesion: 0.09
Nodes (22): 11. macOS integration, 12. Command line, 13. Settings, 14. Permissions and data, 15. Keyboard shortcuts, 16. Troubleshooting and known limitations, 1. The window, 2. Browsing (+14 more)

### Community 34 - "newRulesFix"
Cohesion: 0.08
Nodes (31): mindFix, rulesFix, TestNativePDFBridge(), TestLearnedFoldersAPI(), has(), newMindFix(), TestMindAPIAgentsLimited(), TestMindAPIBasics() (+23 more)

### Community 35 - "NativeChrome"
Cohesion: 0.08
Nodes (12): FlippedView, .isFlipped, Glass, liquid, off, vibrancy, Look, classic (+4 more)

### Community 36 - "os.FileInfo"
Cohesion: 0.11
Nodes (17): folderID, privSnap, brPlan, actPermProblem(), actScriptBlocked(), statFlags(), statFlags(), brExecute() (+9 more)

### Community 37 - "FileMeta"
Cohesion: 0.13
Nodes (11): DefaultMetadata(), DefaultMetadata(), parseMdls(), TestParseMdls(), unreadableReason(), fakeMeta, FileMeta, gatedMeta (+3 more)

### Community 38 - "StromWebView"
Cohesion: 0.13
Nodes (3): 20.11 1.1.1 fixes (user reports: Examplecorp example question, drag & drop, "found nothing", Ollama chat), StromWebView, .pendingDragPaths

### Community 39 - "ExtractPDFBytes"
Cohesion: 0.11
Nodes (26): applyDifferences(), ascii85Decode(), beInt(), dictInt(), dictValue(), ExtractPDFBytes(), glyphRune(), inflate() (+18 more)

### Community 40 - "NewService"
Cohesion: 0.14
Nodes (17): darwinSvc(), probeHome(), TestFFavoritesMissingFolderReported(), TestFFavoritesNewestDecodableWins(), TestFFavoritesRenamedFileListed(), TestFFavoritesUndecodableAndPermission(), TestFWriterOffUntilReadWorked(), NewService() (+9 more)

### Community 41 - "mcp_filter.go"
Cohesion: 0.11
Nodes (24): 19.15 MCP as built (internal/mcp, internal/fsapi/mcp_filter.go), MCPPolicy, mcpRoute, mcpScope, TestChatMCPScope(), init(), LevelFromMap(), looksAbsPath() (+16 more)

### Community 42 - "Fold"
Cohesion: 0.06
Nodes (40): HighlightTerms(), allDigits(), containsWord(), extensionTokens(), fileNameBoost(), hasExtension(), isWordByte(), levenshtein1() (+32 more)

### Community 43 - "invalidate"
Cohesion: 0.14
Nodes (39): applyQuery(), branchBy(), classicList(), endMorph(), fileOnto(), fire(), forget(), invalidate() (+31 more)

### Community 44 - "session"
Cohesion: 0.08
Nodes (20): canaryFix, p1Agent, p1Backend, p1Exchange, p1Session, jsonStrings(), mustJSON(), newCanaryFix() (+12 more)

### Community 45 - "Platform"
Cohesion: 0.15
Nodes (4): fakePlatform, Platform, TrashWithResult(), Darwin

### Community 46 - "extract_office.go"
Cohesion: 0.21
Nodes (20): readCloser, readTagger, toolsCtxReader, attr(), docxXML(), drawingText(), extractDocx(), extractODF() (+12 more)

### Community 47 - "toast"
Cohesion: 0.17
Nodes (25): check(), fallbackToast(), fmtDate(), has(), hook(), openHistory(), doUndo(), load() (+17 more)

### Community 48 - "mustSettings"
Cohesion: 0.09
Nodes (50): collectOllama(), TestChatStreamOllamaNotRunning(), TestOllamaChatOptions(), TestOllamaStreamParserEdgeCases(), TestStreamFirstTokenAndIdleTimeouts(), streamLines(), TestChatServiceRoutingPrivacyLog(), mustSettings() (+42 more)

### Community 49 - "NativeExtractBridge"
Cohesion: 0.06
Nodes (21): 20.10 Native as built (macos/Sources/PDFText.swift, MainMenu.swift, Automation.swift, AppDelegate.swift), Foundation, FoundationModels, StromServerInfo, .current, AppleJob, AppleModelBridge, AppleOnDeviceModel (+13 more)

### Community 51 - "v08_test.go"
Cohesion: 0.08
Nodes (33): tiffBO, tiffBuilder, tiffTag, undoListResp, undoToResp, expandRuleTokens(), TestRuleTokens(), buildTIFF() (+25 more)

### Community 52 - "thumbs_test.go"
Cohesion: 0.08
Nodes (30): bytesReaderAt, slice, textResp, downscale(), encodeThumb(), jpegOrientation(), newRowConverter(), orient() (+22 more)

### Community 53 - "docs_screenshots.py"
Cohesion: 0.19
Nodes (6): make_home(), office(), pdf(), png(), sized(), text()

### Community 54 - "a11y"
Cohesion: 0.12
Nodes (32): a11y(), ai_save(), ai_settings(), ask_chat(), chat_ready(), japi(), last_turn(), learn_days() (+24 more)

### Community 55 - "dirPoller"
Cohesion: 0.07
Nodes (22): dirPoller, editWatcher, fseventsBatch, fseventsWatcher, inotifyBackend, kqueueBackend, pollBackend, pollSig (+14 more)

### Community 56 - "Service"
Cohesion: 0.06
Nodes (17): FavCandidate, FavDiag, Options, Runner, Snapshot, candidateNames(), classifyErr(), diagStatus() (+9 more)

### Community 57 - "sortedKeys"
Cohesion: 0.07
Nodes (18): sortedKeys(), isWordRune(), namePatternOf(), uniqueStrings(), wordsOf(), levelRank(), VirtualList, monthGroups() (+10 more)

### Community 58 - "StromNotifier"
Cohesion: 0.16
Nodes (4): 19.17 Native as built (v1.0, Swift shell), StromNotifier, .supported, UserNotifications

### Community 59 - "attach"
Cohesion: 0.12
Nodes (27): attach(), endDrag(), endSession(), gChange(), gStart(), idle(), loc(), measure() (+19 more)

### Community 60 - ".actionsRun"
Cohesion: 0.09
Nodes (25): Action, actRun, actArgBytes(), actEnv(), actExec(), actInterpreter(), actLookPath(), actPath() (+17 more)

### Community 61 - "syncTree"
Cohesion: 0.15
Nodes (18): ancestors(), cancelAddress(), collapseNode(), currentArea(), cycleArea(), directChild(), editAddress(), expandNode() (+10 more)

### Community 62 - "context.Context"
Cohesion: 0.05
Nodes (27): MindModels, ModelInfo, Streamer, Implementation notes, deviations and tests, recModels, ExecRunner(), pathsOf(), hash32() (+19 more)

### Community 63 - "onPane"
Cohesion: 0.15
Nodes (28): activatePane(), api(), ApiError, applyDualLayout(), assignPaneIds(), checkRestart(), closeTab(), loadTab() (+20 more)

### Community 64 - "tools.js"
Cohesion: 0.09
Nodes (45): actionIcon(), actionsFor(), applicable(), applyMask(), blockedReason(), closeModal(), computeRename(), confirmDlg() (+37 more)

### Community 65 - "ollama_launch_test.go"
Cohesion: 0.05
Nodes (41): fakeLauncher, fakeProc, noLauncher, ollamaAt, OllamaInstall, OllamaLauncher, ollamaManager, OllamaProcess (+33 more)

### Community 66 - "GardenDigest"
Cohesion: 0.12
Nodes (14): 21.2 Privacy evaluator and provider locality (internal/ai), max64(), dateOf(), newProvenance(), trimEntity(), migrateSnapshot(), DigestCluster, DigestDecision (+6 more)

### Community 67 - "17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility"
Cohesion: 0.14
Nodes (14): 17.10 Tests, 17.11 Backend as built (v0.8), 17.13 Native as built (v0.8, Swift shell), 17.1 Shortcuts actions (App Intents) — implements §16.3, 17.2 Native Quick Look (native app), 17.3 Undo history panel, 17.4 Workspaces (named tab sets), 17.5 Smart folders (saved searches) (+6 more)

### Community 68 - "Updates"
Cohesion: 0.09
Nodes (6): experimental(), MainMenu, MenuCommand, FileDragSource, Updates, Sparkle

### Community 69 - "onJobEvent"
Cohesion: 0.15
Nodes (22): cancelConflictJob(), cfCard(), closeConflict(), conflictKeydown(), etaText(), finalizeJob(), finalizeLater(), hideFinishedJobs() (+14 more)

### Community 70 - "Gardener"
Cohesion: 0.12
Nodes (11): countingSource, GardenEntity, Gardener, GardenProposal, GardenRun, GardenSource, GardenSummary, mindGarden (+3 more)

### Community 71 - ".nowMs"
Cohesion: 0.06
Nodes (13): 19.18 Learned working folders (1.1.2, internal/mind/learn.go), fileKey(), fileKey(), embedInput(), extractUser(), newLearnState(), Extractable(), fileKindFor() (+5 more)

### Community 72 - "net/url.Values"
Cohesion: 0.15
Nodes (8): searchResp, fixture, idempotencyKey(), isConnErr(), fakeCall, fakeMind, httpBackend, instanceBackend

### Community 73 - "bindPane"
Cohesion: 0.13
Nodes (27): addRecent(), applyColumnWidths(), applyNav(), bindFilter(), bindPane(), emitSelection(), entryOf(), filterFn() (+19 more)

### Community 74 - "h"
Cohesion: 0.28
Nodes (26): copyText(), h(), openSettings(), checkbox(), copyable(), diagLines(), finderDefaultLabel(), finderWhy() (+18 more)

### Community 75 - "workspaces.go"
Cohesion: 0.23
Nodes (16): Workspace, WorkspacePane, WorkspaceTab, wsResp, normalizeSmart(), smartKindKnown(), validateSmartSetting(), cleanJSONErr() (+8 more)

### Community 76 - "displayName"
Cohesion: 0.18
Nodes (20): addPins(), currentPins(), displayName(), finderFavorites(), folderIcon(), loadChildren(), mapFavorite(), openCrumbMenu() (+12 more)

### Community 77 - "treedata.js"
Cohesion: 0.14
Nodes (23): buildLayout(), byUse(), favorites(), fmtDate(), fold(), fullName(), generate(), hay() (+15 more)

### Community 78 - "tags.go"
Cohesion: 0.20
Nodes (22): tagsReq, tagsResp, FuzzBplist(), TestKnownTags(), TestReadWriteTags(), TestTagCodec(), xattrDir(), ChangeTags() (+14 more)

### Community 79 - "look.test.js"
Cohesion: 0.09
Nodes (14): assert, fs, path, STATIC, test, assert, fs, INFO (+6 more)

### Community 80 - "Strom"
Cohesion: 0.14
Nodes (14): Contributing, Documentation, Experimental features, Features, Install, License, Privacy, Quick start (+6 more)

### Community 81 - "native.js"
Cohesion: 0.11
Nodes (12): call(), editable(), importFromiPhone(), key(), openWorkspace(), run(), sendAppearance(), sendLook() (+4 more)

### Community 82 - "bplist.go"
Cohesion: 0.17
Nodes (17): bpReader, Dict, Set, encCount(), encInt(), encString(), encUint(), IsBplist() (+9 more)

### Community 83 - "watch_test.go"
Cohesion: 0.18
Nodes (16): watchTest, TestWatchInternalSubscription(), changedFor(), countType(), newWatchTest(), TestWatchActivity(), TestWatchCap(), TestWatchClose() (+8 more)

### Community 84 - "extractWith"
Cohesion: 0.17
Nodes (16): extractWith(), runGoExtractor(), docxFixture(), extractT(), mustContain(), odfFixture(), pptxFixture(), segText() (+8 more)

### Community 85 - "time.Time"
Cohesion: 0.05
Nodes (25): LoadPolicy, LogEntry, LogFilter, testClock, TransLog, fakeRun, actShortcutsCache, evHub (+17 more)

### Community 86 - "main"
Cohesion: 0.10
Nodes (20): FinderNewWindowFunc, ExpandPath(), TestMain(), DefaultConfigDir(), RegisterFinderNewWindow(), SettingsDefaults(), StartFolder(), TestStartFolder() (+12 more)

### Community 87 - "privacy_test.go"
Cohesion: 0.26
Nodes (18): BenchmarkPrivacyLevel5000(), fakePrivacy(), itoa(), LocalOrDefault(), newFakeFS(), TestPrivacyCaseInsensitiveVolumeG104(), TestPrivacyConfiguredThroughSymlinkedPrefix(), TestPrivacyIdentityTieMostRestrictive() (+10 more)

### Community 88 - "MovePathCtl"
Cohesion: 0.15
Nodes (17): 21.6 File operations (internal/fsapi, internal/platform, internal/finder), TestCrossDeviceMoveChecks(), TestFCrossDeviceMoveVerifiesAndKeepsMtime(), binaryFallback(), RenameNoReplace(), TempSibling(), CheckRemovable(), copyFile() (+9 more)

### Community 89 - "pilot.test.js"
Cohesion: 0.10
Nodes (8): assert, test, assert, test, assert, test, assert, test

### Community 90 - "pilot.js"
Cohesion: 0.21
Nodes (22): act(), ask(), clamp(), click(), d(), draw(), fire(), hands() (+14 more)

### Community 91 - "draw"
Cohesion: 0.12
Nodes (34): branchPoint(), capsule(), centre(), clamp(), docIcon(), dot(), draw(), drawMorph() (+26 more)

### Community 92 - "19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native"
Cohesion: 0.15
Nodes (13): 19.10 HTTP API (internal, token-protected like the rest), 19.11 iPhone (Continuity), 19.12 Release quality bar (1.0), 19.1 Data model (internal/mind), 19.2 Observation (what feeds the graph), 19.3 Understanding (inference pipeline, background, budgeted), 19.4 Proposals, learning, explanation, 19.5 Views (+5 more)

### Community 94 - "nativeBridge"
Cohesion: 0.36
Nodes (3): nativeBridge, NativeJob, NativeResult

### Community 95 - "openUsage"
Cohesion: 0.23
Nodes (22): fmtSize(), openUsage(), busy(), closeMenu(), fetchUsage(), graft(), index(), load() (+14 more)

### Community 96 - "openRules"
Cohesion: 0.26
Nodes (22): openRules(), actRow(), changed(), condRow(), confirmDiscard(), load(), newFrom(), opsFor() (+14 more)

### Community 97 - "FileKeys"
Cohesion: 0.15
Nodes (7): FileKeys, Keychain, KeyStore, Runner, NewKeychain(), TestKeychainCommands(), writeFileAtomic()

### Community 98 - "Read"
Cohesion: 0.19
Nodes (18): Client, Instance, Forward(), NewClient(), Path(), pidAlive(), Read(), Remove() (+10 more)

### Community 99 - "JobView"
Cohesion: 0.21
Nodes (6): JobConflict, jobStart, JobView, msPtr(), finished(), fixture

### Community 100 - "main"
Cohesion: 0.18
Nodes (16): main(), api(), req(), t_choose(), t_first_start(), t_guard(), t_learned(), t_limits() (+8 more)

### Community 101 - "tree.js"
Cohesion: 0.07
Nodes (47): ago(), anchor(), bigIcon(), branchAt(), carryClaim(), fileById(), fillCard(), fillWhy() (+39 more)

### Community 102 - "Strom — Explorer-style file manager for macOS"
Cohesion: 0.07
Nodes (29): 11.1 System language (i18n), 11.2 Finder setup adoption, 11. v0.5 — "Feels like part of macOS": system language + Finder setup, 12.1 Settings — Apple HIG, 12.2 Security — Apple best practices, 12. Revised plan (supersedes parts of §10–§11), 13. Quality bar for this run: "App Store-level quality, distributed directly", 14. v0.5 — Native macOS app (Swift shell) (+21 more)

### Community 103 - "favorites.go"
Cohesion: 0.19
Nodes (20): FixtureItem, rawFavorite, finderResp, fileURLPath(), BuildFavoritesSFL(), classify(), classifyAll(), field() (+12 more)

### Community 104 - "api"
Cohesion: 0.17
Nodes (27): api(), entryIcon(), field(), lsSet(), openChecksum(), compute(), loadSumFiles(), parseHash() (+19 more)

### Community 105 - "ai/settings.go"
Cohesion: 0.22
Nodes (14): ChatSettings, GardenerSettings, LoadPolicySettings, MCPSettings, ModelOverrides, ProviderConfig, Route, Settings (+6 more)

### Community 106 - "privacy.go"
Cohesion: 0.29
Nodes (7): match, parentEntry, PrivacyInfo, moreRestrictive(), splitComps(), under(), underFold()

### Community 107 - "Changelog"
Cohesion: 0.10
Nodes (20): 0.1.0, 0.2.0, 0.3.0 — "Commander", 0.4.0 — Polish & robustness, 0.5.0 — Native app, 0.6.0 — macOS integration, 0.7.0 — Automation, 0.8.0 — Shortcuts, Quick Look, history, workspaces, smart folders, sync, disk map (+12 more)

### Community 109 - "Mind"
Cohesion: 0.04
Nodes (28): 21.1 Tooling (scripts), 21.3 Content gates (internal/platform, internal/mind), 21.5 Proposal safety (internal/mind proposals, m_*.go), 21.8 Verification and what moved to 1.2.0, 21. v1.1.3 — Safety release (review of 1.1.2), 0. Status, commonDir(), containsStr() (+20 more)

### Community 110 - "f_syncguard.go"
Cohesion: 0.29
Nodes (9): syncPair, syncPlans, syncSnapshot, syncSpec, syncStamp, syncStep, stampNow(), stampOfEntry() (+1 more)

### Community 111 - "fmtSize"
Cohesion: 0.15
Nodes (19): ariaLabel(), fetchVisibleTags(), fmtSize(), isCut(), locLabel(), normTag(), paintTags(), rowHtml() (+11 more)

### Community 112 - "icon"
Cohesion: 0.18
Nodes (21): btn(), commandGroup(), fmtMs(), fold(), fuzzy(), icon(), keycaps(), openActionOutput() (+13 more)

### Community 113 - "treecam.js"
Cohesion: 0.22
Nodes (14): basis(), bring(), clamp(), clampState(), depthOf(), dot(), fly(), keepInView() (+6 more)

### Community 114 - "archIndex"
Cohesion: 0.19
Nodes (6): archIndex, archNode, archVPath(), skipOnExtract(), archParent(), nonRegular()

### Community 115 - "Cocoa"
Cohesion: 0.18
Nodes (8): AVFoundation, Carbon.HIToolbox, Cocoa, TitleBarDoubleClick, Quartz, UniformTypeIdentifiers, Vision, WebKit

### Community 116 - "RegisterExtension"
Cohesion: 0.08
Nodes (24): ChangeHook, CloseHook, Extension, RegisterCloseHook(), RegisterExtension(), statusOf(), init(), init() (+16 more)

### Community 117 - "metaData"
Cohesion: 0.11
Nodes (17): metaData, MetaItem, metaResp, ruleItem, pathContentReadable(), mdlsBatch(), parseMdlsPlist(), plistNum() (+9 more)

### Community 118 - "TrashResult"
Cohesion: 0.18
Nodes (9): finderLikePlatform, nonRestorable, pathPresent(), finderTrash(), Test, isDir(), trashByRename(), TrashResult (+1 more)

### Community 119 - "self_contained"
Cohesion: 0.26
Nodes (3): Client, run(), self_contained()

### Community 120 - "TestReadGateEverySiteDataless"
Cohesion: 0.30
Nodes (12): extractOffice(), readLimited(), cleanText(), extOf(), readPlain(), TestReadPlainText(), checkReadable(), openRegular() (+4 more)

### Community 121 - "PullRegistry"
Cohesion: 0.21
Nodes (7): pull, PullProgress, PullRegistry, PullView, newPullRegistry(), pullErrMessage(), validPullName()

### Community 122 - "ProcessGroup"
Cohesion: 0.20
Nodes (12): ExecRunner(), bsdtarError(), bsdtarExtract(), bsdtarExtractCtx(), bsdtarOpen(), bsdtarPath(), findBsdtar(), globEscape() (+4 more)

### Community 123 - "rename_mask.go"
Cohesion: 0.10
Nodes (35): jsNum, maskCtx, maskEntry, MaskOptions, maskResult, MaskRow, formatDuration(), applyMask() (+27 more)

### Community 124 - "spotlight_test.go"
Cohesion: 0.26
Nodes (13): TestCloudField(), fakeMdfind(), readArgs(), relNames(), TestSpotlightArchiveAlwaysWalks(), TestSpotlightContent(), TestSpotlightFallbacks(), TestSpotlightNames() (+5 more)

### Community 125 - "rulesEngine"
Cohesion: 0.07
Nodes (28): compiledRule, Rule, ruleBaseline, ruleCond, RuleCondition, RuleLogEntry, RuleMatch, RulePlanEntry (+20 more)

### Community 126 - "nonTestAPI"
Cohesion: 0.26
Nodes (9): fakeCall, fakeRunner, nonTestAPI(), TestCloudEndpoint(), TestConnect(), TestEject(), TestPlacesEjectable(), withVolumes() (+1 more)

### Community 127 - "Privacy"
Cohesion: 0.17
Nodes (8): FolderLevel, fsOps, Privacy, levelRank(), NewPrivacy(), newPrivacy(), osFS(), TestPrivacyNameFallbackOnlyForMissingFolders()

### Community 128 - "MovePath"
Cohesion: 0.21
Nodes (16): TestRestoreFromTrashRemovesTrashinfo(), forceCrossDevice(), fread(), fwrite(), TestFCleanupFailedCopyKeepsExisting(), TestFCrossDeviceMoveExistingTargetSurvives(), TestFCrossDeviceMoveRaceKeepsForeignTarget(), TestFFinderTrashFailureFallsBackToHomeTrash() (+8 more)

### Community 129 - "Building and releasing Strom"
Cohesion: 0.18
Nodes (11): Architecture, Build and install on a Mac, Build variants, Building and releasing Strom, Checks, Development server, Documentation screenshots, Publishing a release (+3 more)

### Community 130 - "mcpProc"
Cohesion: 0.15
Nodes (5): bsdtarReader, capReader, qlState, headlessStarter(), mcpProc

### Community 131 - "cmpItem"
Cohesion: 0.19
Nodes (12): bxCmp, cmpItem, cmpState, SyncItem, syncPlanResp, SyncSummary, buildSyncPlan(), syncDecide() (+4 more)

### Community 132 - "Prefs"
Cohesion: 0.27
Nodes (8): Prefs, applyPrefsOverlay(), boolPref(), DefaultPrefs(), NormalizePrefs(), TestNormalizePrefs(), targetPath(), jsonToPlist()

### Community 134 - "openRowMenu"
Cohesion: 0.17
Nodes (16): actionsSub(), canPaste(), checkPasteboard(), copyPathSub(), ejectableVolume(), ejectTarget(), externalPasteboardFiles(), openBackgroundMenu() (+8 more)

### Community 135 - "previewEntry"
Cohesion: 0.20
Nodes (17): appendMarked(), applyPreviewVisibility(), markPassageIn(), openPassage(), passageTermsRe(), previewCurrent(), previewEntry(), previewKind() (+9 more)

### Community 136 - "createPage"
Cohesion: 0.28
Nodes (15): createPage(), applyInfo(), applySymbols(), clearInfo(), layout(), loadSymbols(), markFrame(), post() (+7 more)

### Community 137 - "build"
Cohesion: 0.31
Nodes (15): api(), btn(), build(), addRow(), addTyped(), chosen(), close(), onKey() (+7 more)

### Community 138 - "fakeFS"
Cohesion: 0.14
Nodes (3): fakeFS, fakeInfo, fnode

### Community 140 - "log.Logger"
Cohesion: 0.19
Nodes (9): SetAppLogger(), SetLogger(), appExists(), launchDarwin(), LaunchBrowser(), New(), start(), TestTestTrashEnv() (+1 more)

### Community 141 - "NewTest"
Cohesion: 0.19
Nodes (11): newFFixture(), noTemps(), TestFReplaceJournalsRestorableTrash(), TestFReplaceKeepsOldWhenCopyFails(), TestFReplaceKeepsOldWhenTrashFails(), TestFTrashThroughFinderIsUndoable(), bxNewPick(), TestFoldersWatchedByDefaultBeforeAreDropped() (+3 more)

### Community 142 - "archive.go"
Cohesion: 0.35
Nodes (8): archCache, archRef, archiveFormatOf(), isArchiveEntry(), newArchIndex(), parseArchive(), parseArchivePath(), supportedArchive()

### Community 143 - "setDropTarget"
Cohesion: 0.26
Nodes (14): canDropInto(), clearNativeDrag(), dragFolders(), drop(), dropTargetFrom(), end(), endDrag(), exit() (+6 more)

### Community 144 - "animTo"
Cohesion: 0.20
Nodes (16): animTo(), copyState(), findContent(), fit(), frameLeaf(), frameLeaves(), frameRelated(), frameTopic() (+8 more)

### Community 145 - "newChatFix"
Cohesion: 0.15
Nodes (13): fakeServer, recorded, sseFrame, streamingOllama, newChatFix(), newStreamingOllama(), readSSE(), TestChatCloudNeverGetsLocalPassages() (+5 more)

### Community 146 - "ParsePlist"
Cohesion: 0.20
Nodes (14): KeyedArchiver, UID, URLString, TestParseFavoritesLegacyObjects(), FuzzKeyedArchive(), DecodeKeyedArchive(), NewKeyedArchiver(), sortedKeys() (+6 more)

### Community 147 - "kaDecoder"
Cohesion: 0.24
Nodes (7): bmReader, BookmarkURL, kaDecoder, plistDate(), asUID(), formatUUID(), uidOf()

### Community 148 - "Settings"
Cohesion: 0.05
Nodes (33): defaultsError, defaultsStore, fileStore, settingKind, Settings, settingSpec, SettingsStore, thumbEntry (+25 more)

### Community 149 - "9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation"
Cohesion: 0.22
Nodes (9): 9.1 Feature set and rationale, 9.2 Archive virtual paths, 9.3 New endpoints (backend), 9.4 Actions (automation) format, 9.5 CLI / remote control, 9.6 UI contract additions (frontend), 9.7 Frontend module split and hook interface (v0.3), 9.8 As-built notes (v0.3 integration) (+1 more)

### Community 150 - "Mind"
Cohesion: 0.06
Nodes (23): mindState, rootsResp, newGraph(), newWorkQueue(), Mind, Settings, keepIn(), mustJSON() (+15 more)

### Community 151 - "iapi"
Cohesion: 0.19
Nodes (15): free_port(), host_has_ollama(), calls_of(), iapi(), instance(), ostate(), t_models_off(), t_ollama_autostart() (+7 more)

### Community 152 - "LogWriter"
Cohesion: 0.20
Nodes (7): RedactWriter, TestLogWriterRotation(), TestRedact(), LogWriter, OpenLog(), Redact(), openLogger()

### Community 153 - "Strom — reimplementation plan after the 1.1.2 review"
Cohesion: 0.18
Nodes (11): 1.1.3 — Safety (no Swift change, so the Mac build cannot break), 1.2.0 — Trust (security and architecture; small Swift changes), 1.3.0 — Native services and search by meaning, 1.4.0 — Connections, 1. Architecture decisions (AD), 2. Releases and work packages, 3. Unfinished parts: finish or remove, 4. Extensions that fit the philosophy (+3 more)

### Community 154 - "time.Duration"
Cohesion: 0.08
Nodes (26): HardwareProbe, httpBase, Options, PowerProbe, bxDup, dupFile, dupGroup, sseWriter (+18 more)

### Community 155 - "Strom privacy statement"
Cohesion: 0.18
Nodes (11): Agents (MCP), Deleting everything, Diagnostics export, Experimental features: not in a normal build, Network, Strom Mind, Strom privacy statement, Tree (+3 more)

### Community 157 - "20. v1.1 — Chat with your files (grounded answers with sources)"
Cohesion: 0.25
Nodes (8): 20.1 Full-text extraction (internal/mind/extract*), 20.2 Passages and index, 20.3 Answering, 20.4 API, 20.5 UI, 20.6 Native, 20.7 Tests, 20. v1.1 — Chat with your files (grounded answers with sources)

### Community 158 - "Overview"
Cohesion: 0.08
Nodes (20): healthCache, PowerState, ProviderHealth, RecommendedModel, Schema, staticPower, SystemPower, TestLocality() (+12 more)

### Community 159 - "mcp/schema.go"
Cohesion: 0.23
Nodes (12): TestSchemaValidate(), arr(), boolp(), enum(), integer(), intp(), nonEmpty(), num() (+4 more)

### Community 160 - "meta_exif.go"
Cohesion: 0.35
Nodes (7): exifInfo, tiffEntry, tiffReader, parseExifTime(), parseTIFFExif(), readJPEGExif(), readLocalMetaGated()

### Community 161 - ".next"
Cohesion: 0.32
Nodes (4): asciiHex(), isHex(), pdfLexer, pdfTok

### Community 162 - "Contributing to Strom"
Cohesion: 0.29
Nodes (7): Before you open a pull request, Contributing to Strom, Getting started, License, Principles, Reporting bugs, Test data and examples

### Community 163 - "openRename"
Cohesion: 0.39
Nodes (9): openRename(), loadMeta(), paint(), render(), rowEl(), schedule(), showRenameErrors(), tokenBtn() (+1 more)

### Community 164 - "Experimental features"
Cohesion: 0.29
Nodes (7): Agents (MCP), Ask, context packs and the gardener, Build an experimental Strom, Chat with your files, Experimental features, Language models, Privacy levels with models

### Community 165 - "ParseBookmark"
Cohesion: 0.10
Nodes (16): bmWriter, BookmarkSpec, capBuffer, mcpGuards, mcpIdemEntry, mcpRecorder, BuildBookmark(), ParseBookmark() (+8 more)

### Community 166 - "10. Automation"
Cohesion: 0.33
Nodes (6): 10. Automation, Actions, Apple Shortcuts, Folder rules, Links, Local API for scripts

### Community 167 - "os.File"
Cohesion: 0.40
Nodes (3): actReadCapped(), TestEventLogRotation(), eventLog

### Community 168 - "finder/xattr_linux.go"
Cohesion: 0.70
Nodes (4): getxattr(), mapXattrErr(), removexattr(), setxattr()

### Community 169 - "theme.js"
Cohesion: 0.33
Nodes (8): mode(), apply(), applyFrame(), eachMediaRule(), frames(), api, mediaFor(), set()

### Community 170 - "live.js"
Cohesion: 0.29
Nodes (6): clickAt(), note(), pilot(), send(), toPaths(), wheel()

### Community 171 - "treeview.js"
Cohesion: 0.33
Nodes (7): addButton(), ask(), btn(), inApp(), onKey(), open(), shut()

### Community 172 - "safeSave"
Cohesion: 0.60
Nodes (4): openOfKind(), safeSave(), TestM_RejectionSurvivesSafeSave(), TestM_SafeSaveKeepsOneProposal()

### Community 173 - "navigate"
Cohesion: 0.15
Nodes (20): 17.12 Frontend as built (v0.8, web UI), announce(), closeResultView(), collapseBreadcrumb(), commandList(), goBack(), goForward(), goUp() (+12 more)

### Community 174 - ".add"
Cohesion: 0.36
Nodes (3): decodeCP437(), errTooManyEntries(), normalizeMemberName()

### Community 176 - "CopyControl"
Cohesion: 0.16
Nodes (11): ctlReader, ctlItem(), skippable(), writeZip(), writeZipCtl(), CopyControl, ApplyQuarantine(), GetXattr() (+3 more)

### Community 177 - "Segment"
Cohesion: 0.12
Nodes (22): charsetReader(), collapseSpace(), consume(), cp1252Rune(), decodeCharset(), decodeCP1252(), decodeText(), decodeUTF16() (+14 more)

### Community 180 - ".__init__"
Cohesion: 0.36
Nodes (5): _chunk(), do_GET(), do_POST(), _grounded(), _json()

### Community 181 - "run"
Cohesion: 0.31
Nodes (5): run(), ck(), finish(), step(), sleep()

### Community 182 - "Dirs"
Cohesion: 0.29
Nodes (5): Default(), Dirs, Resolve(), TestResolve(), TestSystemEndpoint()

### Community 183 - "10. v0.4 — "Polish & robustness""
Cohesion: 0.33
Nodes (6): 10.1 Scope, 10.2 Jobs API (backend), 10.3 Thumbnails & Quick Look (backend), 10.4 Settings (backend), 10.5 UI contract additions, 10. v0.4 — "Polish & robustness"

### Community 185 - "fakeOps"
Cohesion: 0.28
Nodes (3): fakeOps, FileOps, Options

### Community 186 - "usageResult"
Cohesion: 0.39
Nodes (5): UsageNode, usageResp, usageResult, usageWalker, computeUsage()

### Community 187 - "watchHub"
Cohesion: 0.13
Nodes (10): 15.1 Clipboard and drag & drop with other apps (native app; browser mode keeps today's behaviour), 15.2 Live refresh (backend + frontend, both modes), 15.3 macOS integration, 15.4 Spotlight search, 15.5 Native bridge protocol (native.js ↔ Swift), 15.6 As built / review notes (v0.6.0), 15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight, watchHub (+2 more)

### Community 188 - "16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules"
Cohesion: 0.25
Nodes (8): 16.1 URL scheme `strom://` (native app; `CFBundleURLTypes`), 16.2 Finder Service "Open in Strom", 16.3 Shortcuts actions (App Intents), 16.4 Folder rules (backend engine + Tools UI), 16.5 Dock menu, global hotkey, Finder folder, 16.6 Actions improvements + server-side rename mask, 16.7 As built (v0.7.0), 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules

### Community 189 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope and design, Security policy, Supported versions

### Community 190 - "TestLocaleHelpers"
Cohesion: 0.67
Nodes (3): envLocale(), localeRegion(), TestLocaleHelpers()

### Community 191 - "parseMtree"
Cohesion: 0.38
Nodes (6): mtreeEntry, mtreeUnvis(), parseMtree(), TestParseMtree(), extractPerm(), FuzzMtree()

### Community 192 - "LoadPolicy"
Cohesion: 0.25
Nodes (3): alwaysPolicy, LoadPolicy, LoadPolicyFunc

### Community 193 - "openConnect"
Cohesion: 0.62
Nodes (7): normalizeServerURL(), openConnect(), connect(), renderRecent(), showError(), recentServers(), saveRecentServers()

### Community 197 - "xmlValue"
Cohesion: 0.48
Nodes (5): xmlText(), xmlValue(), plistNext(), plistText(), plistValue()

### Community 199 - "makeBigDir"
Cohesion: 0.50
Nodes (4): BenchmarkList20k(), BenchmarkListDir20k(), makeBigDir(), TestListLargeDirUnderOneSecond()

### Community 200 - "Agents (MCP)"
Cohesion: 0.50
Nodes (4): Agents (MCP), Choose what agents can see, Set it up, What agents can do

### Community 215 - "go_pkg_time"
Cohesion: 0.08
Nodes (19): exitErr, HTTPError, RejectedError, pickTree, savedSearch, treeFile, treePlace, GardenSchema() (+11 more)

## Knowledge Gaps
- **35 isolated node(s):** `fixture`, `bxFix`, `bxFix`, `.appVersion`, `.logPath` (+30 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 895 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **72 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` connect `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` to `Strom — Explorer-style file manager for macOS`, `.nowMs`, `mcp_filter.go`, `badRequest`, `StromNotifier`, `run`, `Service`?**
  _High betweenness centrality (0.161) - this node is a cross-community bridge._
- **Are the 139 inferred relationships involving `main()` (e.g. with `_reset()` and `t_a11y_dialogs()`) actually correct?**
  _`main()` has 139 INFERRED edges - model-reasoned connections that need verification._
- **What connects `fixture`, `bxFix`, `bxFix` to the rest of the system?**
  _35 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `main.go` be split into smaller, more focused modules?**
  _Cohesion score 0.0794148380355277 - nodes in this community are weakly interconnected._
- **Why does `19.16 Frontend as built (v1.0, web UI)` connect `run` to `bindPane`, `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native`, `FakeOllama`, `navigate`?**
  _High betweenness centrality (0.107) - this node is a cross-community bridge._
- **Should `main` be split into smaller, more focused modules?**
  _Cohesion score 0.03099612548431446 - nodes in this community are weakly interconnected._
- **Why does `API` connect `API` to `net/http.Request`, `testing.T`, `newFixture`, `mcp_filter.go`, `job`, `tags.go`, `badRequest`, `Entry`, `RegisterExtension`, `Settings`, `Dirs`, `watchIdle`, `time.Time`, `thumbs_test.go`, `go_pkg_time`, `watchHub`, `.actionsRun`, `rulesEngine`?**
  _High betweenness centrality (0.093) - this node is a cross-community bridge._