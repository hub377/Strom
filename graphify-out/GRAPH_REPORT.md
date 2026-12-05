# Graph Report - wt-next3  (2026-12-05)

## Corpus Check
- 416 files · ~708,638 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 9 file(s) not represented in the graph (top: (none) 6, .pbxproj 1, .xcworkspacedata 1)

## Summary
- 6947 nodes · 26789 edges · 239 communities (195 shown, 44 thin omitted)
- Extraction: 80% EXTRACTED · 20% INFERRED · 0% AMBIGUOUS · INFERRED: 5471 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `afe5b981`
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
- claimDataFolder
- Credentials
- newFix
- .enqueue
- learnAgg
- chat.js
- Proposal
- job
- Usage
- privacy_test.go
- String
- app.js
- Entry
- smoke.py
- mac-check.sh
- passageStore
- .Chat
- Visible
- newMCPFixture
- Node
- Run
- main
- run
- normalizeSmart
- Service
- frame
- Strom user guide
- newRulesFix
- NativeChrome
- 21.6 File operations (internal/fsapi, internal/platform, internal/finder)
- badRequest
- StromWebView
- ExtractPDFBytes
- NewService
- mcp_filter.go
- Fold
- invalidate
- mindFixtureFiles
- Test
- io.Reader
- toast
- mustSettings
- AppleModelBridge
- QuickLookController
- v08_test.go
- thumbGet
- SaveJSON
- open_chat
- archIndex
- Service
- closeMenus
- StromNotifier
- attach
- .actionsRun
- fixture
- context.Context
- onPane
- tools.js
- .archLookup
- 21. v1.1.3 — Safety release (review of 1.1.2)
- 17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility
- Updates
- onJobEvent
- Gardener
- Mind
- instanceBackend
- bindPane
- h
- normalizeSmart
- archNode
- treedata.js
- Tag
- look.test.js
- Strom
- native.js
- bplist.go
- watch_test.go
- .treeLearnedSave
- sync.Mutex
- main
- privSnap
- .replaceInto
- ref_node_assert
- pilot.js
- draw
- go_pkg_errors
- ContinuityImporter
- Privacy
- openUsage
- openRules
- FileKeys
- Read
- bindPane
- main
- tree.js
- Strom — Explorer-style file manager for macOS
- IssueOf
- api
- ai/settings.go
- fix
- Changelog
- Runner
- Intents.swift
- mcp/schema.go
- auth.test.js
- icon
- treecam.js
- New
- Visible
- .processFile
- OllamaInstall
- extractWith
- dirPoller
- fakeFS
- PullRegistry
- Command
- computeMask
- mask.test.js
- rulesEngine
- Settings
- fmtSize
- TransLog
- Building and releasing Strom
- 4. API contract (JSON)
- cmpItem
- NewSettings
- FakeOllama
- session
- previewEntry
- createPage
- build
- TestE2EHandoverToApp
- Pilot
- Report
- NewTest
- errUnsupportedArchive
- lint.test.js
- animTo
- 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules
- UID
- TransLog
- .extractNodeRaw
- auth.test.js
- ModelWarnings
- fakeFS
- LogWriter
- Strom — reimplementation plan after the 1.1.2 review
- extract_pdf.go
- Strom privacy statement
- maskCtx
- Find
- Overview
- tools.go
- fatmerge/main.go
- Contributing to Strom
- openRename
- Experimental features
- 11. v0.5 — "Feels like part of macOS": system language + Finder setup
- StromConflictPolicy
- isDelim
- thumbState
- theme.js
- live.js
- treeview.js
- api
- runMainCmd
- t_mind_undo
- ValidateJSON
- actTreeText
- watchHub
- jsNum
- t_mind_data
- decodeCharset
- run
- TestExtractOffice
- Privacy
- fix
- Dirs
- refresh
- api
- Security policy
- v08_test.go
- WriteAtomic
- watchBackend
- openConnect
- makeBigDir
- defaultsStore
- finder/xattr_darwin.go
- ParsePlist
- finder/xattr_linux.go
- mkicon.go
- mcpProc
- StromDev
- stromFSEvents
- metaData
- makeBigDir
- mindModelError
- redirectTransport
- provenance
- safeSave
- ExitError
- usage-check.sh
- diag.js
- friendlyErr
- ChainError
- WriteError
- readError
- UnreadableError
- abortError
- TargetExistsError
- fetch-sparkle.sh
- homebrew-cask.sh
- install-cli.sh
- strom
- README.md

## God Nodes (most connected - your core abstractions)
1. `API` - 327 edges
2. `Mind` - 295 edges
3. `main()` - 181 edges
4. `writeJSON()` - 132 edges
5. `newFixture()` - 127 edges
6. `fail()` - 108 edges
7. `newFix()` - 100 edges
8. `AppDelegate` - 88 edges
9. `badRequest()` - 79 edges
10. `h()` - 76 edges

## Surprising Connections (you probably didn't know these)
- `9.2 Archive virtual paths` --references--> `Entry`  [INFERRED]
  docs/DESIGN.md → internal/fsapi/entry.go
- `9.7 Frontend module split and hook interface (v0.3)` --references--> `actionsFor()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `15.3 macOS integration` --references--> `recentServers()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `19.18 Learned working folders (1.1.2, internal/mind/learn.go)` --references--> `navigate()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `3. Security` --references--> `Guard()`  [INFERRED]
  docs/DESIGN.md → internal/fsapi/api.go

## Import Cycles
- 2-file cycle: `internal/fsapi/p1_canary_test.go -> internal/mcp/mcp_test.go -> internal/fsapi/p1_canary_test.go`

## Communities (239 total, 44 thin omitted)

### Community 0 - "main.go"
Cohesion: 0.05
Nodes (79): exitErr, HTTPError, Runner, RejectedError, ArchivedObject, MutableData, UUIDBytes, brResult (+71 more)

### Community 1 - "main"
Cohesion: 0.03
Nodes (80): main(), close_extra_tabs(), cmd(), finder_route(), focus_list(), _icons_view(), mind_reload(), mind_status() (+72 more)

### Community 2 - "API"
Cohesion: 0.03
Nodes (47): RedactWriter, 12.4 Engine lifecycle and diagnostics (1.2.0, AD-4; `lifecycle.go`, `internal/fsapi/lifecycle.go`, `internal/safego`, `internal/fsapi/diagnostics_status.go`), Action, agentPackEntry, API, finderState, lifeState, Pin (+39 more)

### Community 3 - "net/http.Request"
Cohesion: 0.08
Nodes (35): 19.15 MCP as built (internal/mcp, internal/fsapi/mcp_filter.go), allow(), init(), decode(), decodeLimit(), fail(), withErrCode(), writeErr() (+27 more)

### Community 4 - "testing.T"
Cohesion: 0.03
Nodes (133): bxActions, bxExit, bxFix, bxRun, bxSSE, codeResp, TestStopExternalNeverKillsByNameB11(), TestRedact() (+125 more)

### Community 5 - "mind.js"
Cohesion: 0.06
Nodes (108): 20.9 Frontend as built (1.1, web UI), addToClaudeDesktop(), afterDataChange(), aiOf(), aiSettings(), applyBarFilter(), applyPull(), ask() (+100 more)

### Community 6 - "newFixture"
Cohesion: 0.04
Nodes (114): arcEnt, errResp, jobStart, aiChatSpec(), fakeOllama(), TestAIAppleBridgeRoutes(), TestAIGardenRouteAndMCPPolicy(), TestAIModelsAndPullRoutes() (+106 more)

### Community 7 - "claimDataFolder"
Cohesion: 0.16
Nodes (16): Client, Instance, AcquireLock(), LockHeld(), LockOwner(), TestLockExclusiveAndReleased(), TestLockReleasedOnProcessExit(), claimDataFolder() (+8 more)

### Community 8 - "Credentials"
Cohesion: 0.08
Nodes (30): 3. Security, authSetup, Credential, Credentials, credInfo, routeMux, GuardWith(), NewCredentials() (+22 more)

### Community 9 - "newFix"
Cohesion: 0.03
Nodes (124): containsStr(), chatModelsWith(), TestChatSuggestionsGenericThenLearned(), TestEmptyResultExplanations(), TestFileNameTargeting(), TestOnDemandBoundedAndPrivacy(), TestOnDemandIndexOutsideWatchedFolders(), chatFixAt() (+116 more)

### Community 10 - ".enqueue"
Cohesion: 0.05
Nodes (4): 1.2.0 — Trust (security and architecture; small Swift changes), AppDelegate, .appVersion, .logPath

### Community 11 - "learnAgg"
Cohesion: 0.24
Nodes (3): newAgg(), learnAgg, privacyModels

### Community 12 - "chat.js"
Cohesion: 0.08
Nodes (82): actionsEl(), agentsRows(), answerPlain(), ask(), attachLabelOf(), attachPaths(), attachScope(), attachSelection() (+74 more)

### Community 13 - "Proposal"
Cohesion: 0.05
Nodes (34): 19.13 Mind core as built (internal/mind, internal/fsapi/mind_api.go), OpObserver, RegisterOpObserver(), cloneProposal(), mergeableNames(), mergeKey(), mergeTokens(), splitLegal() (+26 more)

### Community 14 - "job"
Cohesion: 0.05
Nodes (46): brItem, job, JobCounts, jobDecision, jobManager, jobReq, JobResult, jobUndo (+38 more)

### Community 15 - "Usage"
Cohesion: 0.05
Nodes (25): Anthropic, Apple, AppleBridge, AppleRequest, AppleResult, autoOllama, ChatMsg, ChatResponse (+17 more)

### Community 16 - "privacy_test.go"
Cohesion: 0.23
Nodes (21): TestPrivacyHardLinkDoesNotLeak(), NewPrivacy(), BenchmarkPrivacyLevel5000(), fakePrivacy(), itoa(), LocalOrDefault(), newFakeFS(), TestPrivacyCaseInsensitiveVolumeG104() (+13 more)

### Community 17 - "String"
Cohesion: 0.10
Nodes (29): AppIntents, AddTagsWithStromIntent, CompressFilesWithStromIntent, CopyFilesWithStromIntent, ExtractArchiveWithStromIntent, FindFilesWithStromIntent, GetCurrentFolderInStromIntent, GetSelectedFilesInStromIntent (+21 more)

### Community 18 - "app.js"
Cohesion: 0.06
Nodes (69): ancestors(), applyThumb(), buildNav(), cancelAddress(), canDropInto(), clearNativeDrag(), closeInfo(), collapseNode() (+61 more)

### Community 19 - "Entry"
Cohesion: 0.05
Nodes (43): branchEntry, Entry, entrySorter, FinderSavedSearch, infoResp, listResp, SmartFolder, smartMatcher (+35 more)

### Community 20 - "smoke.py"
Cohesion: 0.05
Nodes (19): make_home(), office(), pdf(), png(), sized(), text(), serve(), main() (+11 more)

### Community 21 - "mac-check.sh"
Cohesion: 0.07
Nodes (54): die(), say(), build-strom.sh script, bad(), ok(), check.sh script, skip(), step() (+46 more)

### Community 22 - "passageStore"
Cohesion: 0.07
Nodes (24): bm25Tokens(), NewBM25(), sortHits(), TestBM25(), newWorkQueue(), newPassageStore(), passageTexts(), readGobGz() (+16 more)

### Community 23 - ".Chat"
Cohesion: 0.05
Nodes (51): 20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp), 21.7 Window (web/static), Chat history, Index, MCP tools (15 tools now; the two new ones are listed after `strom_open`), Native PDF bridge (for the Swift shell; mirrors the Apple bridge), `POST /api/mind/chat`, `POST /api/mind/passages` (+43 more)

### Community 24 - "Visible"
Cohesion: 0.10
Nodes (14): aliasKey(), bg(), sprintfErr(), validKind(), validName(), firstVis(), monthGroups(), parseDate() (+6 more)

### Community 25 - "newMCPFixture"
Cohesion: 0.11
Nodes (17): 21.4 Agent boundary (internal/fsapi/mcp_filter.go, mind_api.go, internal/mcp), 3. Unfinished parts: finish or remove, mcpFixture, mcpRoute, TestRoutesWithNoCaller(), claudeFixture(), TestClaudeDesktopCreate(), TestClaudeDesktopInvalid() (+9 more)

### Community 26 - "Node"
Cohesion: 0.05
Nodes (38): containsFold(), jaccard(), nameOf(), isBareYear(), decaying(), edgeKey(), entityID(), srcRank() (+30 more)

### Community 27 - "Run"
Cohesion: 0.11
Nodes (12): Streamer, 20.10 Native as built (macos/Sources/PDFText.swift, MainMenu.swift, Automation.swift, AppDelegate.swift), Implementation notes, deviations and tests, Info, StromServerInfo, .current, Collector, .isFinished (+4 more)

### Community 28 - "main"
Cohesion: 0.17
Nodes (20): main(), archive(), close_tree(), clusters(), context_menu(), dual(), end_dual(), icons() (+12 more)

### Community 29 - "run"
Cohesion: 0.10
Nodes (40): addPins(), cloudAction(), computeFolderSizes(), copyText(), currentPins(), ejectableVolume(), ejectTarget(), ejectVolume() (+32 more)

### Community 30 - "normalizeSmart"
Cohesion: 0.15
Nodes (17): Workspace, WorkspacePane, WorkspaceTab, wsResp, normalizeSmart(), smartKindKnown(), validateSmartSetting(), TestSmartAndWorkspaceJSONStable() (+9 more)

### Community 31 - "Service"
Cohesion: 0.05
Nodes (44): AskQuery, AskVocabulary, ChatRequest, ChatRequestSpec, Hardware, HardwareProbe, healthCache, Meta (+36 more)

### Community 32 - "frame"
Cohesion: 0.17
Nodes (19): applyShape(), content(), depth(), flyBy(), frame(), inView(), L(), lim() (+11 more)

### Community 33 - "Strom user guide"
Cohesion: 0.09
Nodes (22): 10. Automation, 11. macOS integration, 12. Command line, 13. Settings, 14. Permissions and data, 15. Keyboard shortcuts, 16. Troubleshooting and known limitations, 1. The window (+14 more)

### Community 34 - "newRulesFix"
Cohesion: 0.05
Nodes (54): mindFix, rulesFix, sseFrame, streamingOllama, newChatFix(), newStreamingOllama(), readSSE(), TestChatCloudNeverGetsLocalPassages() (+46 more)

### Community 35 - "NativeChrome"
Cohesion: 0.08
Nodes (12): FlippedView, .isFlipped, Glass, liquid, off, vibrancy, Look, classic (+4 more)

### Community 36 - "21.6 File operations (internal/fsapi, internal/platform, internal/finder)"
Cohesion: 0.14
Nodes (14): 21.6 File operations (internal/fsapi, internal/platform, internal/finder), TestNoProcessStartOutsideExecx(), TestFCloudOnlyNeverRead(), TestFRuleCloudOnlyHandledAfterDownload(), TestCloudField(), readLocalMeta(), TestVerifyUsesReadGate(), mReadable() (+6 more)

### Community 37 - "badRequest"
Cohesion: 0.06
Nodes (41): maskEntry, MaskOptions, mindOps, badRequest(), codeForStatus(), decodeBulk(), errBody(), errCode() (+33 more)

### Community 38 - "StromWebView"
Cohesion: 0.12
Nodes (3): 20.11 1.1.1 fixes (user reports: Examplecorp example question, drag & drop, "found nothing", Ollama chat), StromWebView, .pendingDragPaths

### Community 39 - "ExtractPDFBytes"
Cohesion: 0.20
Nodes (13): dictInt(), dictValue(), ExtractPDFBytes(), readValue(), refNums(), skipString(), sortedInts(), inflateLimit() (+5 more)

### Community 40 - "NewService"
Cohesion: 0.14
Nodes (17): darwinSvc(), probeHome(), TestFFavoritesMissingFolderReported(), TestFFavoritesNewestDecodableWins(), TestFFavoritesRenamedFileListed(), TestFFavoritesUndecodableAndPermission(), TestFWriterOffUntilReadWorked(), NewService() (+9 more)

### Community 41 - "mcp_filter.go"
Cohesion: 0.15
Nodes (12): MCPPolicy, mcpScope, LevelFromMap(), looksAbsPath(), mcpFilterValue(), mcpFirstHidden(), mcpScrub(), newMCPScope() (+4 more)

### Community 42 - "Fold"
Cohesion: 0.07
Nodes (36): HighlightTerms(), allDigits(), containsWord(), extensionTokens(), fileNameBoost(), hasExtension(), isWordByte(), levenshtein1() (+28 more)

### Community 43 - "invalidate"
Cohesion: 0.14
Nodes (39): applyQuery(), branchBy(), classicList(), endMorph(), fileOnto(), fire(), forget(), invalidate() (+31 more)

### Community 44 - "mindFixtureFiles"
Cohesion: 0.13
Nodes (15): canaryFix, p1Agent, p1Backend, p1Exchange, p1Session, jsonStrings(), mustJSON(), newCanaryFix() (+7 more)

### Community 45 - "Test"
Cohesion: 0.06
Nodes (19): fakePlatform, finderLikePlatform, nonRestorable, nonTestPlatform, Options, replaceResult, pathPresent(), finderTrash() (+11 more)

### Community 46 - "io.Reader"
Cohesion: 0.09
Nodes (37): ctlReader, readCloser, readTagger, toolsCtxReader, charsetReader(), collapseSpace(), consume(), cp1252Rune() (+29 more)

### Community 47 - "toast"
Cohesion: 0.17
Nodes (25): check(), fallbackToast(), field(), fmtDate(), has(), hook(), openHistory(), doUndo() (+17 more)

### Community 48 - "mustSettings"
Cohesion: 0.06
Nodes (63): fakeServer, mindGarden, MindModels, recorded, collectOllama(), TestChatStreamOllamaNotRunning(), TestOllamaChatOptions(), TestOllamaStreamParserEdgeCases() (+55 more)

### Community 49 - "AppleModelBridge"
Cohesion: 0.11
Nodes (12): Foundation, FoundationModels, AppleJob, AppleModelBridge, AppleOnDeviceModel, BridgeError, .errorDescription, timeout (+4 more)

### Community 51 - "v08_test.go"
Cohesion: 0.06
Nodes (42): savedSearch, tiffBO, tiffBuilder, tiffTag, undoListResp, undoToResp, TestFSavedSearchOptionInjection(), expandRuleTokens() (+34 more)

### Community 52 - "thumbGet"
Cohesion: 0.17
Nodes (18): downscale(), encodeThumb(), jpegOrientation(), newRowConverter(), orient(), thumbDims(), tiffOrientation(), decodeResp() (+10 more)

### Community 53 - "SaveJSON"
Cohesion: 0.12
Nodes (32): cleanTemps(), syncDir(), BackupPath(), copyFile(), corruptCopies(), corruptKey(), decodeInto(), DropCopies() (+24 more)

### Community 54 - "open_chat"
Cohesion: 0.12
Nodes (32): a11y(), ai_save(), ai_settings(), ask_chat(), chat_ready(), japi(), last_turn(), learn_days() (+24 more)

### Community 55 - "archIndex"
Cohesion: 0.18
Nodes (10): archCache, archIndex, archRef, mtreeEntry, decodeCP437(), errTooManyEntries(), newArchIndex(), normalizeMemberName() (+2 more)

### Community 56 - "Service"
Cohesion: 0.06
Nodes (44): FavCandidate, FavDiag, FixtureItem, Options, Prefs, rawFavorite, Runner, Service (+36 more)

### Community 57 - "closeMenus"
Cohesion: 0.10
Nodes (33): applyIconSize(), applySettings(), closeMenu(), closeMenus(), closeSub(), fillMenu(), finderPref(), loadSettings() (+25 more)

### Community 58 - "StromNotifier"
Cohesion: 0.17
Nodes (4): 19.17 Native as built (v1.0, Swift shell), StromNotifier, .supported, UserNotifications

### Community 59 - "attach"
Cohesion: 0.12
Nodes (27): attach(), endDrag(), endSession(), gChange(), gStart(), idle(), loc(), measure() (+19 more)

### Community 60 - ".actionsRun"
Cohesion: 0.15
Nodes (16): actRun, actArgBytes(), actEnv(), actExec(), actInterpreter(), actLookPath(), actPath(), actMergeSelect() (+8 more)

### Community 61 - "fixture"
Cohesion: 0.18
Nodes (6): fixture, JobConflict, JobView, searchResp, textResp, undoResp

### Community 62 - "context.Context"
Cohesion: 0.05
Nodes (32): httpBase, ModelInfo, Result, bxDup, dupFile, dupGroup, recModels, ExecRunner() (+24 more)

### Community 63 - "onPane"
Cohesion: 0.09
Nodes (50): 17.12 Frontend as built (v0.8, web UI), 19.16 Frontend as built (v1.0, web UI), activatePane(), announce(), applyDualLayout(), assignPaneIds(), closeResultView(), closeTab() (+42 more)

### Community 64 - "tools.js"
Cohesion: 0.10
Nodes (41): actionIcon(), actionsFor(), applicable(), applyMask(), blockedReason(), closeModal(), computeRename(), confirmDlg() (+33 more)

### Community 65 - ".archLookup"
Cohesion: 0.18
Nodes (25): fakeLauncher, fakeProc, ollamaAt, OllamaStatus, sysLocaleCache, freeAddr(), launchService(), serveOllamaAt() (+17 more)

### Community 66 - "21. v1.1.3 — Safety release (review of 1.1.2)"
Cohesion: 0.10
Nodes (20): 21.1 Tooling (scripts), 21.2 Privacy evaluator and provider locality (internal/ai), 21.5 Proposal safety (internal/mind proposals, m_*.go), 21.8 Verification and what moved to 1.2.0, 21.9 Strom Mind data controls (internal/mind/o_datacontrols.go, o_backup.go, internal/fsapi/mind_data.go), 21. v1.1.3 — Safety release (review of 1.1.2), max64(), mustJSON() (+12 more)

### Community 67 - "17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility"
Cohesion: 0.14
Nodes (14): 17.10 Tests, 17.11 Backend as built (v0.8), 17.13 Native as built (v0.8, Swift shell), 17.1 Shortcuts actions (App Intents) — implements §16.3, 17.2 Native Quick Look (native app), 17.3 Undo history panel, 17.4 Workspaces (named tab sets), 17.5 Smart folders (saved searches) (+6 more)

### Community 68 - "Updates"
Cohesion: 0.08
Nodes (6): experimental(), MainMenu, MenuCommand, FileDragSource, Updates, Sparkle

### Community 69 - "onJobEvent"
Cohesion: 0.15
Nodes (22): cancelConflictJob(), cfCard(), closeConflict(), conflictKeydown(), etaText(), finalizeJob(), finalizeLater(), hideFinishedJobs() (+14 more)

### Community 70 - "Gardener"
Cohesion: 0.09
Nodes (15): countingSource, GardenEntity, Gardener, GardenProposal, GardenRun, GardenSource, GardenSummary, TimeoutError (+7 more)

### Community 71 - "Mind"
Cohesion: 0.03
Nodes (47): mindState, plural(), PassageExtractable(), backoff(), isModelFailure(), TestBackoff(), TestRootOffline(), rootOffline() (+39 more)

### Community 72 - "instanceBackend"
Cohesion: 0.09
Nodes (16): idempotencyKey(), isConnErr(), releasePipe(), TestBackendResponseCap(), Main(), startSession(), NewServer(), Backend (+8 more)

### Community 73 - "bindPane"
Cohesion: 0.16
Nodes (24): addRecent(), applyColumnWidths(), applyNav(), bindFilter(), bindPane(), emitSelection(), entryOf(), filterFn() (+16 more)

### Community 74 - "h"
Cohesion: 0.21
Nodes (31): copyText(), h(), maybe(), openAbout(), fill(), openSettings(), checkbox(), copyable() (+23 more)

### Community 75 - "normalizeSmart"
Cohesion: 0.09
Nodes (26): base_config(), free_port(), host_has_ollama(), kill_fakes(), kill_pid(), calls_of(), iapi(), instance() (+18 more)

### Community 76 - "archNode"
Cohesion: 0.18
Nodes (6): archNode, archVPath(), extractPerm(), skipOnExtract(), archParent(), nonRegular()

### Community 77 - "treedata.js"
Cohesion: 0.14
Nodes (23): buildLayout(), byUse(), favorites(), fmtDate(), fold(), fullName(), generate(), hay() (+15 more)

### Community 78 - "Tag"
Cohesion: 0.17
Nodes (22): Tag, finderResp, tagsResp, FuzzBplist(), TestKnownTags(), TestReadWriteTags(), TestTagCodec(), xattrDir() (+14 more)

### Community 79 - "look.test.js"
Cohesion: 0.08
Nodes (11): assert, El, fs, INFO, page(), path, STATIC, test (+3 more)

### Community 80 - "Strom"
Cohesion: 0.14
Nodes (14): Contributing, Documentation, Experimental features, Features, Install, License, Privacy, Quick start (+6 more)

### Community 81 - "native.js"
Cohesion: 0.11
Nodes (12): call(), editable(), importFromiPhone(), key(), openWorkspace(), run(), sendAppearance(), sendLook() (+4 more)

### Community 82 - "bplist.go"
Cohesion: 0.20
Nodes (15): Dict, Set, encCount(), encInt(), encString(), encUint(), IsBplist(), MarshalBplist() (+7 more)

### Community 83 - "watch_test.go"
Cohesion: 0.17
Nodes (18): watchTest, TestWatchInternalSubscription(), openFDs(), TestWatchInotifyReleasesWatches(), changedFor(), countType(), newWatchTest(), TestWatchActivity() (+10 more)

### Community 84 - ".treeLearnedSave"
Cohesion: 0.27
Nodes (6): treeLearned, treeSlot, EnsurePrivateDir(), SecureAppSupport(), TestSecureAppSupport(), WriteFileAtomic()

### Community 85 - "sync.Mutex"
Cohesion: 0.05
Nodes (26): LoadPolicy, testClock, fakeRun, actShortcutsCache, evHub, handoverState, mcpGuards, mcpIdemEntry (+18 more)

### Community 86 - "main"
Cohesion: 0.09
Nodes (24): Dirs, privateConfigDir(), resolveConfigDir(), TestResolveConfigDir(), Default(), Resolve(), TestResolve(), ExpandPath() (+16 more)

### Community 87 - "privSnap"
Cohesion: 0.26
Nodes (10): folderID, match, parentEntry, PrivacyInfo, privSnap, hardLinkCap(), levelRank(), moreRestrictive() (+2 more)

### Community 88 - ".replaceInto"
Cohesion: 0.08
Nodes (37): TestCrossDeviceMoveChecks(), forceCrossDevice(), fread(), fwrite(), TestFCleanupFailedCopyKeepsExisting(), TestFCrossDeviceMoveExistingTargetSurvives(), TestFCrossDeviceMoveRaceKeepsForeignTarget(), TestFCrossDeviceMoveVerifiesAndKeepsMtime() (+29 more)

### Community 89 - "ref_node_assert"
Cohesion: 0.10
Nodes (8): assert, test, assert, test, assert, test, assert, test

### Community 90 - "pilot.js"
Cohesion: 0.21
Nodes (22): act(), ask(), clamp(), click(), d(), draw(), fire(), hands() (+14 more)

### Community 91 - "draw"
Cohesion: 0.12
Nodes (34): branchPoint(), capsule(), centre(), clamp(), docIcon(), dot(), draw(), drawMorph() (+26 more)

### Community 92 - "go_pkg_errors"
Cohesion: 0.14
Nodes (14): 19.10 HTTP API (internal, token-protected like the rest), 19.11 iPhone (Continuity), 19.12 Release quality bar (1.0), 19.18 Learned working folders (1.1.2, internal/mind/learn.go), 19.1 Data model (internal/mind), 19.2 Observation (what feeds the graph), 19.3 Understanding (inference pipeline, background, budgeted), 19.4 Proposals, learning, explanation (+6 more)

### Community 94 - "Privacy"
Cohesion: 0.20
Nodes (4): nativeBridge, NativeJob, NativeResult, fakeNative

### Community 95 - "openUsage"
Cohesion: 0.26
Nodes (20): fmtSize(), openUsage(), busy(), closeMenu(), fetchUsage(), graft(), index(), load() (+12 more)

### Community 96 - "openRules"
Cohesion: 0.25
Nodes (23): openRules(), actRow(), changed(), condRow(), confirmDiscard(), ensureIphoneInbox(), load(), newFrom() (+15 more)

### Community 97 - "FileKeys"
Cohesion: 0.09
Nodes (15): FileKeys, Keychain, KeyStore, StdinRunner, addCommand(), NewKeychain(), securityQuote(), validKey() (+7 more)

### Community 98 - "Read"
Cohesion: 0.17
Nodes (24): TestPrivateConfigPlainLaunchForwards(), TestShellModeHonoursStromConfig(), Forward(), NewClient(), Path(), pidAlive(), Read(), Remove() (+16 more)

### Community 99 - "bindPane"
Cohesion: 0.19
Nodes (15): actionsSub(), canPaste(), checkPasteboard(), copyPathSub(), externalPasteboardFiles(), openBackgroundMenu(), openRowMenu(), openWith() (+7 more)

### Community 100 - "main"
Cohesion: 0.18
Nodes (16): main(), api(), req(), t_choose(), t_first_start(), t_guard(), t_learned(), t_limits() (+8 more)

### Community 101 - "tree.js"
Cohesion: 0.07
Nodes (47): ago(), anchor(), bigIcon(), branchAt(), carryClaim(), fileById(), fillCard(), fillWhy() (+39 more)

### Community 102 - "Strom — Explorer-style file manager for macOS"
Cohesion: 0.11
Nodes (18): 12.2 Security — Apple best practices, 12. Revised plan (supersedes parts of §10–§11), 13. Quality bar for this run: "App Store-level quality, distributed directly", 14. v0.5 — Native macOS app (Swift shell), 18. (dropped) Expected Files, 1. Goals, 2. Architecture, 5. UI design (+10 more)

### Community 103 - "IssueOf"
Cohesion: 0.17
Nodes (12): TestPrivacyRecoversFromBackup(), Clear(), IssueOf(), Issues(), key(), ReadOnly(), shortName(), TestNewerVersionIsReadOnly() (+4 more)

### Community 104 - "api"
Cohesion: 0.17
Nodes (26): api(), entryIcon(), lsSet(), openChecksum(), compute(), loadSumFiles(), parseHash(), runVerify() (+18 more)

### Community 105 - "ai/settings.go"
Cohesion: 0.17
Nodes (14): ChatSettings, GardenerSettings, LoadPolicySettings, MCPSettings, ModelOverrides, ProviderConfig, Route, Settings (+6 more)

### Community 106 - "fix"
Cohesion: 0.11
Nodes (5): clusterOf(), fix, learnEvent, learnFolder, learnState

### Community 107 - "Changelog"
Cohesion: 0.10
Nodes (21): 0.1.0, 0.2.0, 0.3.0 — "Commander", 0.4.0 — Polish & robustness, 0.5.0 — Native app, 0.6.0 — macOS integration, 0.7.0 — Automation, 0.8.0 — Shortcuts, Quick Look, history, workspaces, smart folders, sync, disk map (+13 more)

### Community 109 - "Intents.swift"
Cohesion: 0.11
Nodes (22): itoa(), TestDiagnosticsStatus(), TestPanickingBackgroundLoopIsRecovered(), addLocked(), clip(), Degraded(), Errors(), handle() (+14 more)

### Community 110 - "mcp/schema.go"
Cohesion: 0.23
Nodes (12): TestSchemaValidate(), arr(), boolp(), enum(), integer(), intp(), nonEmpty(), num() (+4 more)

### Community 111 - "auth.test.js"
Cohesion: 0.09
Nodes (10): assert, fs, path, STATIC, test, assert, fs, path (+2 more)

### Community 112 - "icon"
Cohesion: 0.16
Nodes (22): btn(), commandGroup(), fmtMs(), fold(), fuzzy(), icon(), keycaps(), openActionOutput() (+14 more)

### Community 113 - "treecam.js"
Cohesion: 0.22
Nodes (14): basis(), bring(), clamp(), clampState(), depthOf(), dot(), fly(), keepInView() (+6 more)

### Community 114 - "New"
Cohesion: 0.09
Nodes (18): init(), ForDir(), newRobustState(), New(), TestEventLogRotation(), TestVectorsFileFormat(), RegisterInitHook(), runInitHooks() (+10 more)

### Community 115 - "Visible"
Cohesion: 0.07
Nodes (26): cloneEvidence(), cloneNode(), ctxRank(), round3(), typeRank(), fileKindFor(), humanSize(), renderContextMD() (+18 more)

### Community 116 - ".processFile"
Cohesion: 0.07
Nodes (25): ChangeHook, CloseHook, Extension, tagsReq, RegisterCloseHook(), RegisterExtension(), init(), init() (+17 more)

### Community 117 - "OllamaInstall"
Cohesion: 0.05
Nodes (22): noLauncher, OllamaInstall, OllamaLauncher, ollamaManager, OllamaProcess, sysProcess, SystemLauncher, 1.0.1: Ollama auto-start, Stop Ollama, "Use AI models" (+14 more)

### Community 118 - "extractWith"
Cohesion: 0.07
Nodes (38): actReadCapped(), openRegular(), extractWith(), extractOffice(), readLimited(), runGoExtractor(), segsLen(), extractT() (+30 more)

### Community 119 - "dirPoller"
Cohesion: 0.07
Nodes (23): dirPoller, editWatcher, fseventsBatch, fseventsWatcher, inotifyBackend, kqueueBackend, pollBackend, pollSig (+15 more)

### Community 120 - "fakeFS"
Cohesion: 0.18
Nodes (7): ChatMessage, ChatModels, ChatStep, extractModels, fakeChat, histModels, testModels

### Community 121 - "PullRegistry"
Cohesion: 0.25
Nodes (6): pull, PullRegistry, PullView, newPullRegistry(), pullErrMessage(), validPullName()

### Community 122 - "Command"
Cohesion: 0.18
Nodes (12): Spec, qlState, serveDetached(), buildEnv(), Command(), MinimalEnv(), ProcessGroup(), TestMinimalEnv() (+4 more)

### Community 123 - "computeMask"
Cohesion: 0.21
Nodes (12): maskResult, MaskRow, computeMask(), jsCased(), jsCaseIgnorable(), jsFinalSigma(), jsIsSpace(), jsLower() (+4 more)

### Community 124 - "mask.test.js"
Cohesion: 0.18
Nodes (8): assert, fs, page, path, sink(), test, { vectors }, vm

### Community 125 - "rulesEngine"
Cohesion: 0.04
Nodes (59): brPlan, compiledRule, Rule, RuleAction, ruleBaseline, ruleCond, RuleCondition, ruleExec (+51 more)

### Community 126 - "Settings"
Cohesion: 0.12
Nodes (12): fileStore, settingKind, Settings, settingSpec, SettingsStore, checkUnknownValue(), effectiveSettings(), normalizeSetting() (+4 more)

### Community 127 - "fmtSize"
Cohesion: 0.17
Nodes (17): ariaLabel(), fetchVisibleTags(), fmtSize(), isCut(), locLabel(), normTag(), paintTags(), rowHtml() (+9 more)

### Community 128 - "TransLog"
Cohesion: 0.31
Nodes (6): LogEntry, LogFilter, TransLog, under(), TestTransLogForgetUnder(), NewTransLog()

### Community 129 - "Building and releasing Strom"
Cohesion: 0.18
Nodes (11): Architecture, Build and install on a Mac, Build variants, Building and releasing Strom, Checks, Development server, Documentation screenshots, Publishing a release (+3 more)

### Community 130 - "4. API contract (JSON)"
Cohesion: 0.22
Nodes (9): 4. API contract (JSON), `/api/system`: apiVersion and capabilities, Endpoints, Entry object, Error codes, Platform layer, Process flags, fullDiskAccess() (+1 more)

### Community 131 - "cmpItem"
Cohesion: 0.19
Nodes (12): bxCmp, cmpItem, cmpState, SyncItem, syncPlanResp, SyncSummary, buildSyncPlan(), syncDecide() (+4 more)

### Community 132 - "NewSettings"
Cohesion: 0.18
Nodes (15): FinderNewWindowFunc, NewSettings(), marshalPlistXML(), parsePlistXML(), plistFragment(), RegisterFinderNewWindow(), StartFolder(), defaultsWriteArgs() (+7 more)

### Community 133 - "FakeOllama"
Cohesion: 0.12
Nodes (7): FakeOllama, walk(), _chunk(), do_GET(), do_POST(), _grounded(), _json()

### Community 134 - "session"
Cohesion: 0.31
Nodes (7): exifInfo, tiffEntry, tiffReader, parseExifTime(), parseTIFFExif(), readJPEGExif(), readLocalMetaGated()

### Community 135 - "previewEntry"
Cohesion: 0.13
Nodes (27): appendMarked(), applyPreviewVisibility(), displayName(), folderIcon(), mapFavorite(), markPassageIn(), openCrumbMenu(), openOverflowMenu() (+19 more)

### Community 136 - "createPage"
Cohesion: 0.28
Nodes (15): createPage(), applyInfo(), applySymbols(), clearInfo(), layout(), loadSymbols(), markFrame(), post() (+7 more)

### Community 137 - "build"
Cohesion: 0.31
Nodes (15): api(), btn(), build(), addRow(), addTyped(), chosen(), close(), onKey() (+7 more)

### Community 138 - "TestE2EHandoverToApp"
Cohesion: 0.14
Nodes (12): metaData, MetaItem, metaResp, ruleItem, mdlsBatch(), parseMdlsPlist(), plistNum(), plistStr() (+4 more)

### Community 140 - "Report"
Cohesion: 0.13
Nodes (11): validSecret(), SetAppLogger(), SetLogger(), appExists(), launchDarwin(), LaunchBrowser(), crashToLog(), TestCrashOutputGoesToLog() (+3 more)

### Community 141 - "NewTest"
Cohesion: 0.13
Nodes (19): newFFixture(), noTemps(), TestFReplaceJournalsRestorableTrash(), TestFReplaceKeepsOldWhenCopyFails(), TestFReplaceKeepsOldWhenTrashFails(), TestFTrashThroughFinderIsUndoable(), bxNewPick(), TestFoldersWatchedByDefaultBeforeAreDropped() (+11 more)

### Community 142 - "errUnsupportedArchive"
Cohesion: 0.15
Nodes (14): bsdtarReader, capReader, bsdtarError(), bsdtarExtract(), bsdtarExtractCtx(), bsdtarOpen(), bsdtarPath(), globEscape() (+6 more)

### Community 143 - "lint.test.js"
Cohesion: 0.14
Nodes (12): assert, codeOnly(), DIRS, findAll(), fs, lineOf(), pages, path (+4 more)

### Community 144 - "animTo"
Cohesion: 0.20
Nodes (16): animTo(), copyState(), findContent(), fit(), frameLeaf(), frameLeaves(), frameRelated(), frameTopic() (+8 more)

### Community 145 - "16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules"
Cohesion: 0.25
Nodes (8): 16.1 URL scheme `strom://` (native app; `CFBundleURLTypes`), 16.2 Finder Service "Open in Strom", 16.3 Shortcuts actions (App Intents), 16.4 Folder rules (backend engine + Tools UI), 16.5 Dock menu, global hotkey, Finder folder, 16.6 Actions improvements + server-side rename mask, 16.7 As built (v0.7.0), 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules

### Community 146 - "UID"
Cohesion: 0.20
Nodes (14): KeyedArchiver, UID, URLString, TestParseFavoritesLegacyObjects(), FuzzKeyedArchive(), DecodeKeyedArchive(), NewKeyedArchiver(), sortedKeys() (+6 more)

### Community 147 - "TransLog"
Cohesion: 0.24
Nodes (7): bmReader, BookmarkURL, kaDecoder, plistDate(), asUID(), formatUUID(), uidOf()

### Community 148 - ".extractNodeRaw"
Cohesion: 0.23
Nodes (11): ctlItem(), skippable(), writeZip(), writeZipCtl(), TestIndexExcludedFromTimeMachine(), ApplyQuarantine(), GetXattr(), Quarantine() (+3 more)

### Community 149 - "auth.test.js"
Cohesion: 0.24
Nodes (9): syncPair, syncPlans, syncSnapshot, syncSpec, syncStamp, syncStep, stampNow(), stampOfEntry() (+1 more)

### Community 150 - "ModelWarnings"
Cohesion: 0.33
Nodes (6): anthropicLifecycle, ModelWarning, anthropicStatus(), dateSuffix(), ModelWarnings(), TestModelWarnings()

### Community 151 - "fakeFS"
Cohesion: 0.12
Nodes (5): fakeFS, fakeInfo, fnode, fsOps, osFS()

### Community 152 - "LogWriter"
Cohesion: 0.32
Nodes (4): LogWriter, TestLogWriterRotation(), OpenLog(), openLogger()

### Community 153 - "Strom — reimplementation plan after the 1.1.2 review"
Cohesion: 0.17
Nodes (11): 21.3 Content gates (internal/platform, internal/mind), 0. Status, 1.1.3 — Safety (no Swift change, so the Mac build cannot break), 1.3.0 — Native services and search by meaning, 1.4.0 — Connections, 1. Architecture decisions (AD), 2. Releases and work packages, 4. Extensions that fit the philosophy (+3 more)

### Community 154 - "extract_pdf.go"
Cohesion: 0.20
Nodes (12): applyDifferences(), ascii85Decode(), asciiHex(), beInt(), glyphRune(), intBE(), isHex(), parseCMap() (+4 more)

### Community 155 - "Strom privacy statement"
Cohesion: 0.18
Nodes (11): Agents (MCP), Deleting everything, Diagnostics export, Experimental features: not in a normal build, Network, Strom Mind, Strom privacy statement, Tree (+3 more)

### Community 156 - "maskCtx"
Cohesion: 0.25
Nodes (11): maskCtx, formatDuration(), parseDurationValue(), applyMask(), maskMetaToken(), maskMetaValue(), maskToken(), pad2() (+3 more)

### Community 157 - "Find"
Cohesion: 0.40
Nodes (6): Find(), find(), isExecutable(), TestNoPathLookup(), Tool(), findBsdtar()

### Community 158 - "Overview"
Cohesion: 0.33
Nodes (6): PowerState, staticPower, SystemPower, ParsePower(), runOut(), TestLoadPolicy()

### Community 159 - "tools.go"
Cohesion: 0.08
Nodes (46): maskVector, maskVectorMeta, isMissingRoute(), isNotFound(), withIdempotencyKey(), TestHTTPBackendErrors(), TestReadLineLimits(), resourceErr() (+38 more)

### Community 160 - "fatmerge/main.go"
Cohesion: 0.27
Nodes (5): bytesReaderAt, slice, main(), roundUp(), run()

### Community 162 - "Contributing to Strom"
Cohesion: 0.29
Nodes (7): Before you open a pull request, Contributing to Strom, Getting started, License, Principles, Reporting bugs, Test data and examples

### Community 163 - "openRename"
Cohesion: 0.33
Nodes (10): openRename(), loadMeta(), paint(), render(), rowEl(), schedule(), showRenameErrors(), tokenBtn() (+2 more)

### Community 164 - "Experimental features"
Cohesion: 0.29
Nodes (7): Agents (MCP), Ask, context packs and the gardener, Build an experimental Strom, Chat with your files, Experimental features, Language models, Privacy levels with models

### Community 165 - "11. v0.5 — "Feels like part of macOS": system language + Finder setup"
Cohesion: 0.10
Nodes (17): 11.1 System language (i18n), 11.2 Finder setup adoption, 11. v0.5 — "Feels like part of macOS": system language + Finder setup, CapBuffer, bmWriter, Bookmark, BookmarkSpec, BuildBookmark() (+9 more)

### Community 166 - "StromConflictPolicy"
Cohesion: 0.17
Nodes (8): AVFoundation, Carbon.HIToolbox, Cocoa, TitleBarDoubleClick, Quartz, UniformTypeIdentifiers, Vision, WebKit

### Community 167 - "isDelim"
Cohesion: 0.27
Nodes (5): isDelim(), pdfLength(), streamStart(), pdfLexer, pdfTok

### Community 168 - "thumbState"
Cohesion: 0.46
Nodes (3): thumbEntry, thumbFlight, thumbState

### Community 169 - "theme.js"
Cohesion: 0.33
Nodes (8): mode(), apply(), applyFrame(), eachMediaRule(), frames(), api, mediaFor(), set()

### Community 170 - "live.js"
Cohesion: 0.29
Nodes (6): clickAt(), note(), pilot(), send(), toPaths(), wheel()

### Community 171 - "treeview.js"
Cohesion: 0.33
Nodes (7): addButton(), ask(), btn(), inApp(), onKey(), open(), shut()

### Community 173 - "runMainCmd"
Cohesion: 0.54
Nodes (8): launchURL(), pageToken(), TestBrowserModeHasNoNativeBridge(), TestShellHandshake(), tokenRequest(), runMainCmd(), TestInstanceLifecycleAndCLIForward(), TestSettingsStartQuitAndLog()

### Community 174 - "t_mind_undo"
Cohesion: 0.48
Nodes (5): t_mind_undo(), accept(), click(), wait(), why()

### Community 175 - "ValidateJSON"
Cohesion: 0.38
Nodes (5): Schema, TestSchemaValidate(), extractJSONText(), ParseSchema(), ValidateJSON()

### Community 176 - "actTreeText"
Cohesion: 0.33
Nodes (5): actTreeText(), jsExpand(), replaceAll(), plistEscape(), writePlistValue()

### Community 177 - "watchHub"
Cohesion: 0.29
Nodes (7): 8. Strom Mind, Forget a folder, delete Strom Mind data, Learned working folders, Meaning in the sidebar, Privacy per folder, Proposals inbox, Related and Why

### Community 178 - "jsNum"
Cohesion: 0.33
Nodes (3): jsNum, jsNumberString(), TestJSNumberString()

### Community 180 - "decodeCharset"
Cohesion: 0.26
Nodes (10): fakeCall, fakeRunner, appleScriptString(), nonTestAPI(), TestCloudEndpoint(), TestConnect(), TestEject(), TestPlacesEjectable() (+2 more)

### Community 181 - "run"
Cohesion: 0.31
Nodes (5): run(), ck(), finish(), step(), sleep()

### Community 182 - "TestExtractOffice"
Cohesion: 0.53
Nodes (6): docxFixture(), odfFixture(), pptxFixture(), TestExtractOffice(), writeZip(), xlsxFixture()

### Community 183 - "Privacy"
Cohesion: 0.16
Nodes (5): FolderLevel, pathGate, Privacy, newPrivacy(), Report()

### Community 185 - "fix"
Cohesion: 0.22
Nodes (9): 9.1 Feature set and rationale, 9.2 Archive virtual paths, 9.3 New endpoints (backend), 9.4 Actions (automation) format, 9.5 CLI / remote control, 9.6 UI contract additions (frontend), 9.7 Frontend module split and hook interface (v0.3), 9.8 As-built notes (v0.3 integration) (+1 more)

### Community 186 - "Dirs"
Cohesion: 0.25
Nodes (8): 20.1 Full-text extraction (internal/mind/extract*), 20.2 Passages and index, 20.3 Answering, 20.4 API, 20.5 UI, 20.6 Native, 20.7 Tests, 20. v1.1 — Chat with your files (grounded answers with sources)

### Community 187 - "refresh"
Cohesion: 0.13
Nodes (37): 15.1 Clipboard and drag & drop with other apps (native app; browser mode keeps today's behaviour), 15.2 Live refresh (backend + frontend, both modes), 15.3 macOS integration, 15.4 Spotlight search, 15.5 Native bridge protocol (native.js ↔ Swift), 15.6 As built / review notes (v0.6.0), 15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight, afterMutation() (+29 more)

### Community 188 - "api"
Cohesion: 0.33
Nodes (5): api(), ApiError, checkRestart(), quitApp(), serverRestarted()

### Community 189 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope and design, Security policy, Supported versions

### Community 190 - "v08_test.go"
Cohesion: 0.39
Nodes (5): UsageNode, usageResp, usageResult, usageWalker, computeUsage()

### Community 191 - "WriteAtomic"
Cohesion: 0.29
Nodes (9): 12.1 Settings — Apple HIG, writeFileAtomicMode(), keepCopy(), writeFileAtomic(), writeStreamAtomic(), WriteAtomic(), writeAtomic(), WriteStreamAtomic() (+1 more)

### Community 192 - "watchBackend"
Cohesion: 0.25
Nodes (3): alwaysPolicy, LoadPolicy, LoadPolicyFunc

### Community 193 - "openConnect"
Cohesion: 0.62
Nodes (7): normalizeServerURL(), openConnect(), connect(), renderRecent(), showError(), recentServers(), saveRecentServers()

### Community 194 - "makeBigDir"
Cohesion: 0.50
Nodes (4): BenchmarkList20k(), BenchmarkListDir20k(), makeBigDir(), TestListLargeDirUnderOneSecond()

### Community 195 - "defaultsStore"
Cohesion: 0.36
Nodes (3): defaultsError, defaultsStore, isDefaultsNotFound()

### Community 196 - "finder/xattr_darwin.go"
Cohesion: 0.70
Nodes (4): getxattr(), mapXattrErr(), removexattr(), setxattr()

### Community 197 - "ParsePlist"
Cohesion: 0.48
Nodes (5): xmlText(), xmlValue(), plistNext(), plistText(), plistValue()

### Community 198 - "finder/xattr_linux.go"
Cohesion: 0.70
Nodes (4): getxattr(), mapXattrErr(), removexattr(), setxattr()

### Community 199 - "mkicon.go"
Cohesion: 0.33
Nodes (6): 10.1 Scope, 10.2 Jobs API (backend), 10.3 Thumbnails & Quick Look (backend), 10.4 Settings (backend), 10.5 UI contract additions, 10. v0.4 — "Polish & robustness"

### Community 209 - "safeSave"
Cohesion: 0.67
Nodes (4): openOfKind(), safeSave(), TestM_RejectionSurvivesSafeSave(), TestM_SafeSaveKeepsOneProposal()

### Community 211 - "usage-check.sh"
Cohesion: 0.83
Nodes (3): n(), pct(), usage-check.sh script

### Community 275 - "README.md"
Cohesion: 0.25
Nodes (5): graphify, Agents (MCP), Choose what agents can see, Set it up, What agents can do

## Knowledge Gaps
- **32 isolated node(s):** `.appVersion`, `.logPath`, `AVFoundation`, `Vision`, `AppIntents` (+27 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 859 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **44 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` connect `go_pkg_errors` to `net/http.Request`, `Strom — Explorer-style file manager for macOS`, `Proposal`, `StromNotifier`, `Service`, `onPane`?**
  _High betweenness centrality (0.125) - this node is a cross-community bridge._
- **What connects `.appVersion`, `.logPath`, `AVFoundation` to the rest of the system?**
  _32 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `main.go` be split into smaller, more focused modules?**
  _Cohesion score 0.05187687314755021 - nodes in this community are weakly interconnected._
- **Why does `API` connect `API` to `main.go`, `net/http.Request`, `testing.T`, `newFixture`, `Credentials`, `Report`, `NewTest`, `job`, `Entry`, `newMCPFixture`, `newRulesFix`, `badRequest`, `mcp_filter.go`, `Test`, `thumbGet`, `.actionsRun`, `fixture`, `Tag`, `.treeLearnedSave`, `sync.Mutex`, `main`, `.replaceInto`, `.processFile`, `rulesEngine`, `Settings`?**
  _High betweenness centrality (0.106) - this node is a cross-community bridge._
- **Should `main` be split into smaller, more focused modules?**
  _Cohesion score 0.031246094238220223 - nodes in this community are weakly interconnected._
- **Why does `19.16 Frontend as built (v1.0, web UI)` connect `onPane` to `run`, `refresh`, `go_pkg_errors`, `FakeOllama`?**
  _High betweenness centrality (0.093) - this node is a cross-community bridge._
- **Should `API` be split into smaller, more focused modules?**
  _Cohesion score 0.02915793883535819 - nodes in this community are weakly interconnected._