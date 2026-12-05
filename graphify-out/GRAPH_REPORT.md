# Graph Report - wt-next3  (2026-12-05)

## Corpus Check
- 408 files · ~699,437 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 9 file(s) not represented in the graph (top: (none) 6, .pbxproj 1, .xcworkspacedata 1)

## Summary
- 6842 nodes · 25959 edges · 240 communities (194 shown, 46 thin omitted)
- Extraction: 80% EXTRACTED · 20% INFERRED · 0% AMBIGUOUS · INFERRED: 5293 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `a36fa16a`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- go_pkg_time
- main
- RegisterExtension
- net/http.Request
- bxNew
- mind.js
- newFixture
- platform.go
- go_pkg_strings
- newFix
- .GetSettings
- chat.js
- Proposal
- job
- Usage
- Command
- String
- app.js
- Entry
- smoke.py
- mac-check.sh
- passageStore
- .Chat
- Visible
- tools.go
- time.Time
- Run
- main
- run
- sprintf
- Service
- frame
- Strom user guide
- newRulesFix
- NativeChrome
- os.FileInfo
- badRequest
- StromWebView
- ExtractPDFBytes
- NewService
- mcp_filter.go
- Fold
- invalidate
- mindFixtureFiles
- Test
- Segment
- toast
- mustSettings
- AppleModelBridge
- QuickLookController
- AppDelegate
- downscale
- go_pkg_errors
- open_chat
- StaleError
- Service
- time.Time
- StromNotifier
- attach
- .actionsRun
- .archLookup
- context.Context
- updateChrome
- tools.js
- .archLookup
- 21. v1.1.3 — Safety release (review of 1.1.2)
- 17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility
- Updates
- onJobEvent
- Gardener
- ollamaManager
- instanceBackend
- bindPane
- h
- normalizeSmart
- displayName
- treedata.js
- Tag
- look.test.js
- Strom
- native.js
- bplist.go
- watch_test.go
- extractWith
- sync.Mutex
- main
- os.FileInfo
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
- badRequest
- closeMenus
- main
- tree.js
- Strom — Explorer-style file manager for macOS
- newMCPFixture
- api
- ai/settings.go
- .genMergesLocked
- Changelog
- Runner
- Intents.swift
- claimDataFolder
- fmtSize
- icon
- treecam.js
- archIndex
- bplist.go
- .processFile
- OllamaInstall
- TestExtractOffice
- .Launch
- fakeFS
- PullRegistry
- extractKind
- rename_mask.go
- metaData
- os.FileInfo
- defaultsStore
- Privacy
- session
- Building and releasing Strom
- claimDataFolder
- cmpItem
- Credentials
- FakeOllama
- session
- previewEntry
- createPage
- build
- TestE2EHandoverToApp
- Pilot
- Report
- ParsePlist
- fixture
- openRowMenu
- animTo
- mask.test.js
- UID
- TransLog
- Settings
- auth.test.js
- newMindFix
- TestForgetFolder
- LogWriter
- Strom — reimplementation plan after the 1.1.2 review
- time.Duration
- Strom privacy statement
- El
- mask.test.js
- Overview
- sseWriter
- fatmerge/main.go
- ParseBookmark
- Contributing to Strom
- openRename
- Experimental features
- 11. v0.5 — "Feels like part of macOS": system language + Finder setup
- StromConflictPolicy
- TransLog
- .ServeHTTP
- theme.js
- live.js
- treeview.js
- api
- Read
- compileCondition
- dictValue
- copyTree
- watchHub
- 4. API contract (JSON)
- ExitError
- decodeCharset
- run
- LoadPolicy
- TestE2EHandoverToApp
- fix
- Dirs
- t_mind_undo
- t_mind_data
- Security policy
- v08_test.go
- Load
- watchBackend
- openConnect
- 21.6 File operations (internal/fsapi, internal/platform, internal/finder)
- api
- SaveJSON
- ParsePlist
- MinimalEnv
- mkicon.go
- Agents (MCP)
- StromDev
- stromFSEvents
- makeBigDir
- .close
- redirectTransport
- finder/xattr_darwin.go
- finder/xattr_linux.go
- ExitError
- usage-check.sh
- diag.js
- ChainError
- friendlyErr
- routeMux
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
1. `API` - 308 edges
2. `Mind` - 274 edges
3. `main()` - 181 edges
4. `writeJSON()` - 131 edges
5. `newFixture()` - 121 edges
6. `fail()` - 108 edges
7. `newFix()` - 100 edges
8. `AppDelegate` - 88 edges
9. `badRequest()` - 79 edges
10. `h()` - 76 edges

## Surprising Connections (you probably didn't know these)
- `9.2 Archive virtual paths` --references--> `Entry`  [INFERRED]
  docs/DESIGN.md → internal/fsapi/entry.go
- `19.18 Learned working folders (1.1.2, internal/mind/learn.go)` --references--> `navigate()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `9.7 Frontend module split and hook interface (v0.3)` --references--> `actionsFor()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `15.3 macOS integration` --references--> `recentServers()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `Routes (token-protected; JSON; errors `{"error": msg}` with 400/404/409/502)` --references--> `GardenRun`  [INFERRED]
  docs/DESIGN.md → internal/ai/gardener.go

## Import Cycles
- 2-file cycle: `internal/fsapi/p1_canary_test.go -> internal/mcp/mcp_test.go -> internal/fsapi/p1_canary_test.go`

## Communities (240 total, 46 thin omitted)

### Community 0 - "go_pkg_time"
Cohesion: 0.10
Nodes (15): brResult, bxBR, claudeResp, cmpReq, credKey, diagReq, errResp, Handshake (+7 more)

### Community 1 - "main"
Cohesion: 0.03
Nodes (80): main(), close_extra_tabs(), cmd(), finder_route(), focus_list(), _icons_view(), mind_reload(), mind_status() (+72 more)

### Community 2 - "RegisterExtension"
Cohesion: 0.03
Nodes (41): agentPackEntry, API, ChangeHook, finderState, Options, Pin, pinsDoc, pinsResp (+33 more)

### Community 3 - "net/http.Request"
Cohesion: 0.09
Nodes (29): allow(), init(), decode(), decodeLimit(), fail(), queryBool(), withErrCode(), writeErr() (+21 more)

### Community 4 - "bxNew"
Cohesion: 0.03
Nodes (123): bxActions, bxExit, bxFix, bxRun, bxSSE, codeResp, TestStopExternalNeverKillsByNameB11(), parseExtList() (+115 more)

### Community 5 - "mind.js"
Cohesion: 0.05
Nodes (123): 20.1 Full-text extraction (internal/mind/extract*), 20.2 Passages and index, 20.3 Answering, 20.4 API, 20.5 UI, 20.6 Native, 20.7 Tests, 20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp) (+115 more)

### Community 6 - "newFixture"
Cohesion: 0.04
Nodes (107): arcEnt, aiChatSpec(), TestAIAppleBridgeRoutes(), TestAIOllamaStartStopRoutes(), TestAISettingsRoute(), setBsdtarPath(), TestBsdtarBackedArchive(), decodeCP437() (+99 more)

### Community 7 - "platform.go"
Cohesion: 0.13
Nodes (35): branchEntry, ckResult, createReq, httpError, listResp, opResp, opResult, pickRoots (+27 more)

### Community 8 - "go_pkg_strings"
Cohesion: 0.17
Nodes (24): jsonMember, linkReq, rootsResp, detectIndent(), insertMember(), lineDiff(), marshalIndented(), mergeClaudeConfig() (+16 more)

### Community 9 - "newFix"
Cohesion: 0.04
Nodes (102): TestLogListsSourceFoldersB09(), chatModelsWith(), TestChatSuggestionsGenericThenLearned(), TestEmptyResultExplanations(), TestFileNameTargeting(), TestOnDemandBoundedAndPrivacy(), TestOnDemandIndexOutsideWatchedFolders(), TestBareYears() (+94 more)

### Community 11 - ".GetSettings"
Cohesion: 0.05
Nodes (23): commonDir(), containsStr(), countUnder(), walkSkipped(), rootOffline(), rootReachable(), decayWeight(), nameHash() (+15 more)

### Community 12 - "chat.js"
Cohesion: 0.08
Nodes (82): actionsEl(), agentsRows(), answerPlain(), ask(), attachLabelOf(), attachPaths(), attachScope(), attachSelection() (+74 more)

### Community 13 - "Proposal"
Cohesion: 0.06
Nodes (27): 21.5 Proposal safety (internal/mind proposals, m_*.go), transferLabel(), plural(), cloneProposal(), copyEdge(), IsAgentSource(), outProposal(), SourceLabel() (+19 more)

### Community 14 - "job"
Cohesion: 0.04
Nodes (59): job, JobConflict, JobCounts, jobDecision, jobManager, JobResult, jobStart, jobUndo (+51 more)

### Community 15 - "Usage"
Cohesion: 0.05
Nodes (25): Apple, AppleBridge, AppleRequest, AppleResult, autoOllama, ChatMsg, ChatRequest, ChatResponse (+17 more)

### Community 16 - "Command"
Cohesion: 0.27
Nodes (8): Spec, qlState, Command(), ProcessGroup(), syscallKillGroup(), TestQuicklookDarwin(), headlessStarter(), keepPipe()

### Community 17 - "String"
Cohesion: 0.19
Nodes (6): StromAPI, StromIntentError, .errorDescription, StromPage, stromTagErrors(), stromTagNames()

### Community 18 - "app.js"
Cohesion: 0.06
Nodes (69): ancestors(), applyThumb(), buildNav(), cancelAddress(), canDropInto(), clearNativeDrag(), closeInfo(), collapseNode() (+61 more)

### Community 19 - "Entry"
Cohesion: 0.09
Nodes (28): Entry, entrySorter, FinderSavedSearch, infoResp, SmartFolder, smartMatcher, smartResp, isArchiveEntry() (+20 more)

### Community 20 - "smoke.py"
Cohesion: 0.05
Nodes (19): make_home(), office(), pdf(), png(), sized(), text(), serve(), main() (+11 more)

### Community 21 - "mac-check.sh"
Cohesion: 0.07
Nodes (54): die(), say(), build-strom.sh script, bad(), ok(), check.sh script, skip(), step() (+46 more)

### Community 22 - "passageStore"
Cohesion: 0.06
Nodes (30): NewBM25(), sortHits(), TestBM25(), TestChunkSegments(), normalizeText(), newWorkQueue(), ChunkSegments(), newPassageStore() (+22 more)

### Community 23 - ".Chat"
Cohesion: 0.06
Nodes (42): Chat history, Shared shapes, chatBody, agentChatAnswer(), TestAgentChatAnswerShape(), chatPrompt(), chatPromptFor(), cloneSources() (+34 more)

### Community 24 - "Visible"
Cohesion: 0.07
Nodes (26): 19.13 Mind core as built (internal/mind, internal/fsapi/mind_api.go), OpObserver, RegisterOpObserver(), containsFold(), cloneEvidence(), cloneNode(), ctxRank(), nameOf() (+18 more)

### Community 25 - "tools.go"
Cohesion: 0.06
Nodes (56): maskVector, maskVectorMeta, isMissingRoute(), isNotFound(), withIdempotencyKey(), TestHTTPBackendErrors(), TestSchemaValidate(), resourceErr() (+48 more)

### Community 26 - "time.Time"
Cohesion: 0.07
Nodes (13): walkTarget(), decaying(), edgeKey(), srcRank(), symmetric(), TestUndoLinkToExistingEntityRestoresPrevious(), applyPattern(), Graph (+5 more)

### Community 27 - "Run"
Cohesion: 0.13
Nodes (9): 20.10 Native as built (macos/Sources/PDFText.swift, MainMenu.swift, Automation.swift, AppDelegate.swift), StromServerInfo, .current, Collector, .isFinished, ExtractJob, NativeExtractBridge, Outcome (+1 more)

### Community 28 - "main"
Cohesion: 0.17
Nodes (20): main(), archive(), close_tree(), clusters(), context_menu(), dual(), end_dual(), icons() (+12 more)

### Community 29 - "run"
Cohesion: 0.13
Nodes (37): 15.1 Clipboard and drag & drop with other apps (native app; browser mode keeps today's behaviour), 15.2 Live refresh (backend + frontend, both modes), 15.3 macOS integration, 15.4 Spotlight search, 15.5 Native bridge protocol (native.js ↔ Swift), 15.6 As built / review notes (v0.6.0), 15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight, afterMutation() (+29 more)

### Community 30 - "sprintf"
Cohesion: 0.07
Nodes (26): bg(), fileKindFor(), humanSize(), renderContextMD(), sanitizePackName(), uniqueDir(), uniqueName(), sprintf() (+18 more)

### Community 31 - "Service"
Cohesion: 0.08
Nodes (25): AskQuery, AskVocabulary, ChatRequestSpec, Hardware, HardwareProbe, Meta, Provider, Service (+17 more)

### Community 32 - "frame"
Cohesion: 0.17
Nodes (19): applyShape(), content(), depth(), flyBy(), frame(), inView(), L(), lim() (+11 more)

### Community 33 - "Strom user guide"
Cohesion: 0.09
Nodes (22): 10. Automation, 11. macOS integration, 12. Command line, 13. Settings, 14. Permissions and data, 15. Keyboard shortcuts, 16. Troubleshooting and known limitations, 1. The window (+14 more)

### Community 34 - "newRulesFix"
Cohesion: 0.06
Nodes (47): rulesFix, TestFCloudOnlyNeverRead(), findResult(), TestFRuleCloudOnlyCompressExtract(), TestFRuleCloudOnlyHandledAfterDownload(), TestCloudField(), TestRuleProposePlace(), cond() (+39 more)

### Community 35 - "NativeChrome"
Cohesion: 0.08
Nodes (12): FlippedView, .isFlipped, Glass, liquid, off, vibrancy, Look, classic (+4 more)

### Community 36 - "os.FileInfo"
Cohesion: 0.08
Nodes (29): brPlan, ruleSig, linkInfo(), linkInfo(), actPermProblem(), actScriptBlocked(), cloudOnlyPath(), contentReadable() (+21 more)

### Community 37 - "badRequest"
Cohesion: 0.05
Nodes (55): brItem, CloseHook, Extension, jobReq, mindOps, actPathsFromText(), badRequest(), codeForStatus() (+47 more)

### Community 38 - "StromWebView"
Cohesion: 0.13
Nodes (3): 20.11 1.1.1 fixes (user reports: Examplecorp example question, drag & drop, "found nothing", Ollama chat), StromWebView, .pendingDragPaths

### Community 39 - "ExtractPDFBytes"
Cohesion: 0.08
Nodes (30): applyDifferences(), ascii85Decode(), asciiHex(), beInt(), dictInt(), dictValue(), ExtractPDFBytes(), glyphRune() (+22 more)

### Community 40 - "NewService"
Cohesion: 0.15
Nodes (18): darwinSvc(), probeHome(), TestFCandidateNames(), TestFFavoritesMissingFolderReported(), TestFFavoritesNewestDecodableWins(), TestFFavoritesRenamedFileListed(), TestFFavoritesUndecodableAndPermission(), TestFWriterOffUntilReadWorked() (+10 more)

### Community 41 - "mcp_filter.go"
Cohesion: 0.10
Nodes (21): 19.15 MCP as built (internal/mcp, internal/fsapi/mcp_filter.go), MCPPolicy, mcpScope, TestChatMCPScope(), TestAgentAnswersCarryNoHiddenCounts(), init(), withMCPHeader(), LevelFromMap() (+13 more)

### Community 42 - "Fold"
Cohesion: 0.06
Nodes (42): Implementation notes, deviations and tests, bm25Tokens(), HighlightTerms(), allDigits(), containsWord(), extensionTokens(), fileNameBoost(), hasExtension() (+34 more)

### Community 43 - "invalidate"
Cohesion: 0.14
Nodes (39): applyQuery(), branchBy(), classicList(), endMorph(), fileOnto(), fire(), forget(), invalidate() (+31 more)

### Community 44 - "mindFixtureFiles"
Cohesion: 0.09
Nodes (25): fakeServer, mindGarden, MindModels, recorded, modelFailed(), TestMindModelsReportFailures(), TestModelFailedClassification(), MindAsk() (+17 more)

### Community 45 - "Test"
Cohesion: 0.06
Nodes (25): fakePlatform, finderLikePlatform, nonRestorable, nonTestPlatform, replaceResult, SetAppLogger(), SetLogger(), appExists() (+17 more)

### Community 46 - "Segment"
Cohesion: 0.11
Nodes (31): ctlReader, readCloser, readTagger, toolsCtxReader, collapseSpace(), emlBody(), extractEML(), headingLoc() (+23 more)

### Community 47 - "toast"
Cohesion: 0.17
Nodes (25): check(), fallbackToast(), field(), fmtDate(), has(), hook(), openHistory(), doUndo() (+17 more)

### Community 48 - "mustSettings"
Cohesion: 0.13
Nodes (37): collectOllama(), TestChatStreamOllamaNotRunning(), TestOllamaChatOptions(), TestOllamaStreamParserEdgeCases(), TestStreamFirstTokenAndIdleTimeouts(), streamLines(), TestChatServiceRoutingPrivacyLog(), mustSettings() (+29 more)

### Community 49 - "AppleModelBridge"
Cohesion: 0.12
Nodes (10): FoundationModels, AppleJob, AppleModelBridge, AppleOnDeviceModel, BridgeError, .errorDescription, timeout, unavailable (+2 more)

### Community 51 - "AppDelegate"
Cohesion: 0.06
Nodes (4): AppDelegate, .appVersion, .logPath, Info

### Community 52 - "downscale"
Cohesion: 0.12
Nodes (23): downscale(), encodeThumb(), jpegOrientation(), newRowConverter(), orient(), thumbDims(), tiffOrientation(), decodeResp() (+15 more)

### Community 53 - "go_pkg_errors"
Cohesion: 0.15
Nodes (4): ArchivedObject, MutableData, UUIDBytes, tagsReq

### Community 54 - "open_chat"
Cohesion: 0.12
Nodes (32): a11y(), ai_save(), ai_settings(), ask_chat(), chat_ready(), japi(), last_turn(), learn_days() (+24 more)

### Community 55 - "StaleError"
Cohesion: 0.06
Nodes (25): dirPoller, editWatcher, fseventsBatch, fseventsWatcher, inotifyBackend, kqueueBackend, pollBackend, pollSig (+17 more)

### Community 56 - "Service"
Cohesion: 0.06
Nodes (43): FavCandidate, FavDiag, FixtureItem, Options, Prefs, rawFavorite, Runner, Service (+35 more)

### Community 57 - "time.Time"
Cohesion: 0.11
Nodes (12): aliasKey(), extFamily(), sizeClose(), versionStem(), chooseKeep(), itoa64(), sortedKeys(), logit() (+4 more)

### Community 58 - "StromNotifier"
Cohesion: 0.16
Nodes (4): 19.17 Native as built (v1.0, Swift shell), StromNotifier, .supported, UserNotifications

### Community 59 - "attach"
Cohesion: 0.12
Nodes (27): attach(), endDrag(), endSession(), gChange(), gStart(), idle(), loc(), measure() (+19 more)

### Community 60 - ".actionsRun"
Cohesion: 0.09
Nodes (22): Action, actRun, actArgBytes(), actExec(), actInterpreter(), actLookPath(), actExisting(), actMergeSelect() (+14 more)

### Community 61 - ".archLookup"
Cohesion: 0.14
Nodes (11): errArchive(), extOf(), TestKinds(), looksBinary(), openRegular(), RawContentType(), trimPartialRune(), thumbFromReader() (+3 more)

### Community 62 - "context.Context"
Cohesion: 0.05
Nodes (33): ModelInfo, Result, bxDup, dupFile, dupGroup, recModels, ExecRunner(), execStdin() (+25 more)

### Community 63 - "updateChrome"
Cohesion: 0.09
Nodes (50): 17.12 Frontend as built (v0.8, web UI), 19.16 Frontend as built (v1.0, web UI), activatePane(), announce(), applyDualLayout(), assignPaneIds(), closeResultView(), closeTab() (+42 more)

### Community 64 - "tools.js"
Cohesion: 0.10
Nodes (41): actionIcon(), actionsFor(), applicable(), applyMask(), blockedReason(), closeModal(), computeRename(), confirmDlg() (+33 more)

### Community 65 - ".archLookup"
Cohesion: 0.20
Nodes (22): ollamaAt, testClock, freeAddr(), launchService(), serveOllamaAt(), TestOllamaConcurrentCallersOneStart(), TestOllamaLaunchVerifies(), TestOllamaLazyStartOnConnectionRefused() (+14 more)

### Community 66 - "21. v1.1.3 — Safety release (review of 1.1.2)"
Cohesion: 0.14
Nodes (12): 21.2 Privacy evaluator and provider locality (internal/ai), max64(), dateOf(), newProvenance(), trimEntity(), DigestCluster, DigestDecision, DigestFolder (+4 more)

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
Cohesion: 0.14
Nodes (10): countingSource, GardenEntity, Gardener, GardenProposal, GardenRun, GardenSource, GardenSummary, gardenProblem() (+2 more)

### Community 71 - "ollamaManager"
Cohesion: 0.04
Nodes (36): mindState, init(), ForDir(), PassageExtractable(), newRobustState(), newGraph(), equalStrings(), keepIn() (+28 more)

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
Cohesion: 0.21
Nodes (17): Workspace, WorkspacePane, WorkspaceTab, wsResp, normalizeSmart(), smartKindKnown(), validateSmartSetting(), TestSmartAndWorkspaceJSONStable() (+9 more)

### Community 76 - "displayName"
Cohesion: 0.10
Nodes (40): addPins(), cloudAction(), computeFolderSizes(), copyText(), currentPins(), ejectableVolume(), ejectTarget(), ejectVolume() (+32 more)

### Community 77 - "treedata.js"
Cohesion: 0.14
Nodes (23): buildLayout(), byUse(), favorites(), fmtDate(), fold(), fullName(), generate(), hay() (+15 more)

### Community 78 - "Tag"
Cohesion: 0.21
Nodes (21): Tag, finderResp, tagsResp, FuzzBplist(), TestKnownTags(), TestReadWriteTags(), TestTagCodec(), xattrDir() (+13 more)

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
Cohesion: 0.21
Nodes (15): Dict, Set, encCount(), encInt(), encString(), encUint(), IsBplist(), MarshalBplist() (+7 more)

### Community 83 - "watch_test.go"
Cohesion: 0.17
Nodes (18): watchTest, TestWatchInternalSubscription(), openFDs(), TestWatchInotifyReleasesWatches(), changedFor(), countType(), newWatchTest(), TestWatchActivity() (+10 more)

### Community 84 - "extractWith"
Cohesion: 0.06
Nodes (39): extractKind(), extractWith(), normalizeSegments(), extractOffice(), readLimited(), runGoExtractor(), segsLen(), stripXML() (+31 more)

### Community 85 - "sync.Mutex"
Cohesion: 0.10
Nodes (13): LoadPolicy, fakeRun, actShortcutsCache, evHub, handoverState, openTemps, stallMap, thumbEntry (+5 more)

### Community 86 - "main"
Cohesion: 0.11
Nodes (24): privateConfigDir(), resolveConfigDir(), TestResolveConfigDir(), FinderNewWindowFunc, ExpandPath(), TestMain(), DefaultConfigDir(), RegisterFinderNewWindow() (+16 more)

### Community 87 - "os.FileInfo"
Cohesion: 0.11
Nodes (25): fakeFS, fakeInfo, fnode, TestPrivacyHardLinkDoesNotLeak(), NewPrivacy(), BenchmarkPrivacyLevel5000(), fakePrivacy(), itoa() (+17 more)

### Community 88 - ".replaceInto"
Cohesion: 0.22
Nodes (8): copyFile(), copyTree(), CopyTreeReport(), topExists(), unwrapAbort(), CopyXattrs(), CopyControl, copyState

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
Cohesion: 0.12
Nodes (10): FileKeys, Keychain, KeyStore, StdinRunner, addCommand(), NewKeychain(), securityQuote(), validKey() (+2 more)

### Community 98 - "badRequest"
Cohesion: 0.19
Nodes (23): Instance, TestPrivateConfigPlainLaunchForwards(), TestShellModeHonoursStromConfig(), Forward(), NewClient(), Path(), pidAlive(), Read() (+15 more)

### Community 99 - "closeMenus"
Cohesion: 0.10
Nodes (33): applyIconSize(), applySettings(), closeMenu(), closeMenus(), closeSub(), fillMenu(), finderPref(), loadSettings() (+25 more)

### Community 100 - "main"
Cohesion: 0.18
Nodes (16): main(), api(), req(), t_choose(), t_first_start(), t_guard(), t_learned(), t_limits() (+8 more)

### Community 101 - "tree.js"
Cohesion: 0.07
Nodes (47): ago(), anchor(), bigIcon(), branchAt(), carryClaim(), fileById(), fillCard(), fillWhy() (+39 more)

### Community 102 - "Strom — Explorer-style file manager for macOS"
Cohesion: 0.07
Nodes (30): 11.1 System language (i18n), 11.2 Finder setup adoption, 11. v0.5 — "Feels like part of macOS": system language + Finder setup, 12.2 Security — Apple best practices, 12. Revised plan (supersedes parts of §10–§11), 13. Quality bar for this run: "App Store-level quality, distributed directly", 14. v0.5 — Native macOS app (Swift shell), 16.1 URL scheme `strom://` (native app; `CFBundleURLTypes`) (+22 more)

### Community 103 - "newMCPFixture"
Cohesion: 0.09
Nodes (26): base_config(), free_port(), host_has_ollama(), kill_fakes(), kill_pid(), calls_of(), iapi(), instance() (+18 more)

### Community 104 - "api"
Cohesion: 0.17
Nodes (26): api(), entryIcon(), lsSet(), openChecksum(), compute(), loadSumFiles(), parseHash(), runVerify() (+18 more)

### Community 105 - "ai/settings.go"
Cohesion: 0.11
Nodes (20): anthropicLifecycle, ChatSettings, GardenerSettings, LoadPolicySettings, MCPSettings, ModelOverrides, ModelWarning, ProviderConfig (+12 more)

### Community 106 - ".genMergesLocked"
Cohesion: 0.29
Nodes (6): jaccard(), mergeableNames(), mergeKey(), mergeTokens(), splitLegal(), TestM_MergeableNames()

### Community 107 - "Changelog"
Cohesion: 0.10
Nodes (21): 0.1.0, 0.2.0, 0.3.0 — "Commander", 0.4.0 — Polish & robustness, 0.5.0 — Native app, 0.6.0 — macOS integration, 0.7.0 — Automation, 0.8.0 — Shortcuts, Quick Look, history, workspaces, smart folders, sync, disk map (+13 more)

### Community 109 - "Intents.swift"
Cohesion: 0.25
Nodes (16): AppIntents, AddTagsWithStromIntent, CompressFilesWithStromIntent, CopyFilesWithStromIntent, ExtractArchiveWithStromIntent, FindFilesWithStromIntent, GetCurrentFolderInStromIntent, GetSelectedFilesInStromIntent (+8 more)

### Community 110 - "claimDataFolder"
Cohesion: 0.15
Nodes (16): Client, AcquireLock(), LockHeld(), LockOwner(), TestLockExclusiveAndReleased(), TestLockReleasedOnProcessExit(), claimDataFolder(), httpClient() (+8 more)

### Community 111 - "fmtSize"
Cohesion: 0.17
Nodes (17): ariaLabel(), fetchVisibleTags(), fmtSize(), isCut(), locLabel(), normTag(), paintTags(), rowHtml() (+9 more)

### Community 112 - "icon"
Cohesion: 0.16
Nodes (22): btn(), commandGroup(), fmtMs(), fold(), fuzzy(), icon(), keycaps(), openActionOutput() (+14 more)

### Community 113 - "treecam.js"
Cohesion: 0.22
Nodes (14): basis(), bring(), clamp(), clampState(), depthOf(), dot(), fly(), keepInView() (+6 more)

### Community 114 - "archIndex"
Cohesion: 0.17
Nodes (7): archNode, archVPath(), extractPerm(), skipOnExtract(), skippable(), archParent(), nonRegular()

### Community 115 - "bplist.go"
Cohesion: 0.18
Nodes (8): AVFoundation, Carbon.HIToolbox, Cocoa, TitleBarDoubleClick, Quartz, UniformTypeIdentifiers, Vision, WebKit

### Community 116 - ".processFile"
Cohesion: 0.12
Nodes (8): backoff(), isModelFailure(), TestBackoff(), embedInput(), extractUser(), Extractable(), QueueStatus, Status

### Community 117 - "OllamaInstall"
Cohesion: 0.07
Nodes (15): fakeLauncher, fakeProc, noLauncher, OllamaInstall, OllamaLauncher, ollamaManager, OllamaProcess, OllamaStatus (+7 more)

### Community 118 - "TestExtractOffice"
Cohesion: 0.53
Nodes (6): docxFixture(), odfFixture(), pptxFixture(), TestExtractOffice(), writeZip(), xlsxFixture()

### Community 119 - ".Launch"
Cohesion: 0.19
Nodes (8): SystemLauncher, isDefaultOllamaHost(), ollamaHost(), serveDetached(), TestOllamaDetectMatrix(), TestOllamaHostAndAppLaunch(), TestVerifyOwned(), VerifyOwned()

### Community 120 - "fakeFS"
Cohesion: 0.18
Nodes (6): ChatModels, ChatStep, extractModels, fakeChat, histModels, testModels

### Community 121 - "PullRegistry"
Cohesion: 0.28
Nodes (6): pull, PullRegistry, PullView, newPullRegistry(), pullErrMessage(), validPullName()

### Community 122 - "extractKind"
Cohesion: 0.83
Nodes (4): mtreeUnvis(), parseMtree(), TestParseMtree(), FuzzMtree()

### Community 123 - "rename_mask.go"
Cohesion: 0.11
Nodes (30): jsNum, maskEntry, MaskOptions, maskResult, MaskRow, compileFind(), computeMask(), jsCased() (+22 more)

### Community 124 - "metaData"
Cohesion: 0.26
Nodes (10): fakeCall, fakeRunner, appleScriptString(), nonTestAPI(), TestCloudEndpoint(), TestConnect(), TestEject(), TestPlacesEjectable() (+2 more)

### Community 125 - "os.FileInfo"
Cohesion: 0.11
Nodes (14): compiledRule, Rule, ruleBaseline, RuleLogEntry, RuleMatch, RulePlanEntry, ruleRunOut, rulesDoc (+6 more)

### Community 126 - "defaultsStore"
Cohesion: 0.17
Nodes (10): defaultsError, defaultsStore, marshalPlistXML(), parsePlistXML(), plistEscape(), plistFragment(), writePlistValue(), defaultsWriteArgs() (+2 more)

### Community 127 - "Privacy"
Cohesion: 0.11
Nodes (16): folderID, FolderLevel, fsOps, match, parentEntry, pathGate, Privacy, PrivacyInfo (+8 more)

### Community 128 - "session"
Cohesion: 0.12
Nodes (27): TestCrossDeviceMoveChecks(), TestRestoreFromTrashRemovesTrashinfo(), forceCrossDevice(), fread(), fwrite(), TestFCleanupFailedCopyKeepsExisting(), TestFCrossDeviceMoveExistingTargetSurvives(), TestFCrossDeviceMoveRaceKeepsForeignTarget() (+19 more)

### Community 129 - "Building and releasing Strom"
Cohesion: 0.18
Nodes (11): Architecture, Build and install on a Mac, Build variants, Building and releasing Strom, Checks, Development server, Documentation screenshots, Publishing a release (+3 more)

### Community 130 - "claimDataFolder"
Cohesion: 0.17
Nodes (10): bsdtarReader, capReader, bsdtarError(), bsdtarExtract(), bsdtarExtractCtx(), bsdtarOpen(), bsdtarPath(), globEscape() (+2 more)

### Community 131 - "cmpItem"
Cohesion: 0.12
Nodes (20): bxCmp, cmpItem, cmpState, SyncItem, syncPair, syncPlanResp, syncPlans, syncSnapshot (+12 more)

### Community 132 - "Credentials"
Cohesion: 0.08
Nodes (27): authSetup, Credential, Credentials, credInfo, GuardWith(), NewCredentials(), NewSecret(), authAllowed() (+19 more)

### Community 133 - "FakeOllama"
Cohesion: 0.12
Nodes (7): FakeOllama, walk(), _chunk(), do_GET(), do_POST(), _grounded(), _json()

### Community 134 - "session"
Cohesion: 0.26
Nodes (8): exifInfo, tiffEntry, tiffReader, parseExifTime(), parseTIFFExif(), readJPEGExif(), readLocalMetaGated(), TestExifReader()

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
Cohesion: 0.13
Nodes (14): metaData, MetaItem, metaResp, ruleItem, pathContentReadable(), parseMdlsPlist(), plistNum(), plistStr() (+6 more)

### Community 140 - "Report"
Cohesion: 0.23
Nodes (9): Clear(), key(), ReadOnly(), Report(), shortName(), TestReportAndClear(), entry, Issue (+1 more)

### Community 141 - "ParsePlist"
Cohesion: 0.20
Nodes (14): URLString, TestParseFavoritesLegacyObjects(), FuzzKeyedArchive(), FuzzXMLPlist(), DecodeKeyedArchive(), NewKeyedArchiver(), TestKeyedArchiveRoundtrip(), TestKeyedArchiveXMLAndUnknownClass() (+6 more)

### Community 142 - "fixture"
Cohesion: 0.33
Nodes (5): archCache, archIndex, archRef, newArchIndex(), parseArchive()

### Community 143 - "openRowMenu"
Cohesion: 0.19
Nodes (15): actionsSub(), canPaste(), checkPasteboard(), copyPathSub(), externalPasteboardFiles(), openBackgroundMenu(), openRowMenu(), openWith() (+7 more)

### Community 144 - "animTo"
Cohesion: 0.20
Nodes (16): animTo(), copyState(), findContent(), fit(), frameLeaf(), frameLeaves(), frameRelated(), frameTopic() (+8 more)

### Community 145 - "mask.test.js"
Cohesion: 0.11
Nodes (18): 21.4 Agent boundary (internal/fsapi/mcp_filter.go, mind_api.go, internal/mcp), 3. Unfinished parts: finish or remove, mcpFixture, mcpRoute, TestRoutesWithNoCaller(), claudeFixture(), TestClaudeDesktopCreate(), TestClaudeDesktopInvalid() (+10 more)

### Community 146 - "UID"
Cohesion: 0.50
Nodes (4): KeyedArchiver, UID, sortedKeys(), toAny()

### Community 147 - "TransLog"
Cohesion: 0.24
Nodes (7): bmReader, BookmarkURL, kaDecoder, plistDate(), asUID(), formatUUID(), uidOf()

### Community 148 - "Settings"
Cohesion: 0.10
Nodes (17): fileStore, settingKind, Settings, settingSpec, SettingsStore, checkUnknownValue(), effectiveSettings(), NewSettings() (+9 more)

### Community 149 - "auth.test.js"
Cohesion: 0.14
Nodes (5): assert, fs, path, STATIC, test

### Community 150 - "newMindFix"
Cohesion: 0.05
Nodes (43): canaryFix, mindFix, p1Agent, p1Backend, p1Exchange, p1Session, sseFrame, streamingOllama (+35 more)

### Community 151 - "TestForgetFolder"
Cohesion: 0.18
Nodes (13): gone(), script(), TestContextCancelKillsProcessGroup(), TestDetachedSurvivesContext(), TestOutputCap(), TestRunExitAndStdin(), TestSecretNotInArgv(), TestTimeoutKillsProcessGroup() (+5 more)

### Community 152 - "LogWriter"
Cohesion: 0.15
Nodes (9): LogWriter, RedactWriter, TestLogWriterRotation(), TestRedact(), OpenLog(), Redact(), actReadCapped(), openRegular() (+1 more)

### Community 153 - "Strom — reimplementation plan after the 1.1.2 review"
Cohesion: 0.15
Nodes (12): 21.3 Content gates (internal/platform, internal/mind), 0. Status, 1.1.3 — Safety (no Swift change, so the Mac build cannot break), 1.2.0 — Trust (security and architecture; small Swift changes), 1.3.0 — Native services and search by meaning, 1.4.0 — Connections, 1. Architecture decisions (AD), 2. Releases and work packages (+4 more)

### Community 154 - "time.Duration"
Cohesion: 0.10
Nodes (21): Anthropic, httpBase, OpenAI, Options, PowerProbe, TimeoutError, NewAnthropic(), TestChatStreamProviders() (+13 more)

### Community 155 - "Strom privacy statement"
Cohesion: 0.18
Nodes (11): Agents (MCP), Deleting everything, Diagnostics export, Experimental features: not in a normal build, Network, Strom Mind, Strom privacy statement, Tree (+3 more)

### Community 157 - "mask.test.js"
Cohesion: 0.18
Nodes (8): assert, fs, page, path, sink(), test, { vectors }, vm

### Community 158 - "Overview"
Cohesion: 0.10
Nodes (18): healthCache, PowerState, ProviderHealth, RecommendedModel, Schema, staticPower, SystemPower, ParsePower() (+10 more)

### Community 159 - "sseWriter"
Cohesion: 0.22
Nodes (9): 9.1 Feature set and rationale, 9.2 Archive virtual paths, 9.3 New endpoints (backend), 9.4 Actions (automation) format, 9.5 CLI / remote control, 9.6 UI contract additions (frontend), 9.7 Frontend module split and hook interface (v0.3), 9.8 As-built notes (v0.3 integration) (+1 more)

### Community 160 - "fatmerge/main.go"
Cohesion: 0.27
Nodes (5): bytesReaderAt, slice, main(), roundUp(), run()

### Community 161 - "ParseBookmark"
Cohesion: 0.16
Nodes (4): CapBuffer, mcpGuards, mcpIdemEntry, mcpRecorder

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
Cohesion: 0.31
Nodes (8): bmWriter, BookmarkSpec, BuildBookmark(), ParseBookmark(), TestBookmarkCorrupt(), TestBookmarkRelativeURL(), TestBookmarkRoundtrip(), FuzzBookmark()

### Community 166 - "StromConflictPolicy"
Cohesion: 0.24
Nodes (7): StromConflictPolicy, keepBoth, replace, skip, StromSearchScope, contents, names

### Community 167 - "TransLog"
Cohesion: 0.31
Nodes (6): LogEntry, LogFilter, TransLog, under(), TestTransLogForgetUnder(), NewTransLog()

### Community 168 - ".ServeHTTP"
Cohesion: 0.36
Nodes (8): 3. Security, authorize(), CredentialOf(), credentialsOf(), forceAgent(), RouteClass(), concrete(), TestRouteCredentialTableComplete()

### Community 169 - "theme.js"
Cohesion: 0.33
Nodes (8): mode(), apply(), applyFrame(), eachMediaRule(), frames(), api, mediaFor(), set()

### Community 170 - "live.js"
Cohesion: 0.29
Nodes (6): clickAt(), note(), pilot(), send(), toPaths(), wheel()

### Community 171 - "treeview.js"
Cohesion: 0.33
Nodes (7): addButton(), ask(), btn(), inApp(), onKey(), open(), shut()

### Community 173 - "Read"
Cohesion: 0.31
Nodes (4): mtreeEntry, errTooManyEntries(), normalizeMemberName(), TestNormalizeMemberName()

### Community 174 - "compileCondition"
Cohesion: 0.29
Nodes (7): usageCache, usageCacheEntry, UsageNode, usageResp, usageResult, usageWalker, computeUsage()

### Community 175 - "dictValue"
Cohesion: 0.33
Nodes (9): maskCtx, formatDuration(), applyMask(), maskMetaToken(), maskMetaValue(), maskToken(), pad2(), substrSpec() (+1 more)

### Community 176 - "copyTree"
Cohesion: 0.33
Nodes (6): 10.1 Scope, 10.2 Jobs API (backend), 10.3 Thumbnails & Quick Look (backend), 10.4 Settings (backend), 10.5 UI contract additions, 10. v0.4 — "Polish & robustness"

### Community 177 - "watchHub"
Cohesion: 0.29
Nodes (7): 8. Strom Mind, Forget a folder, delete Strom Mind data, Learned working folders, Meaning in the sidebar, Privacy per folder, Proposals inbox, Related and Why

### Community 178 - "4. API contract (JSON)"
Cohesion: 0.22
Nodes (9): 4. API contract (JSON), `/api/system`: apiVersion and capabilities, Endpoints, Entry object, Error codes, Platform layer, Process flags, fullDiskAccess() (+1 more)

### Community 179 - "ExitError"
Cohesion: 0.24
Nodes (10): ruleCond, RuleCondition, compileCondition(), compileRule(), parseRuleDay(), parseRuleDays(), parseRuleSize(), ruleGlobOK() (+2 more)

### Community 180 - "decodeCharset"
Cohesion: 0.28
Nodes (9): charsetReader(), consume(), cp1252Rune(), decodeCharset(), decodeCP1252(), decodeText(), decodeUTF16(), init() (+1 more)

### Community 181 - "run"
Cohesion: 0.31
Nodes (5): run(), ck(), finish(), step(), sleep()

### Community 183 - "TestE2EHandoverToApp"
Cohesion: 0.20
Nodes (14): e2eEnv(), startMCP(), stromBinary(), TestE2EAgainstRunningServer(), TestE2EStartsHeadlessServer(), newSessionWith(), testHome(), TestToolsNothingShared() (+6 more)

### Community 185 - "fix"
Cohesion: 0.05
Nodes (23): chatFixAt(), TestChatExtractiveAndFallbacks(), TestChatModelCloudGatingAndHistory(), TestPassageIndexRetrieveAndPrivacy(), TestPassagesNativeTruncated(), pdfFixture(), TestExtractNativeAndFallbacks(), openOfKind() (+15 more)

### Community 186 - "Dirs"
Cohesion: 0.29
Nodes (5): Dirs, Default(), Resolve(), TestResolve(), TestSystemEndpoint()

### Community 187 - "t_mind_undo"
Cohesion: 0.48
Nodes (5): t_mind_undo(), accept(), click(), wait(), why()

### Community 189 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope and design, Security policy, Supported versions

### Community 190 - "v08_test.go"
Cohesion: 0.05
Nodes (42): fixture, savedSearch, searchResp, textResp, tiffBO, tiffBuilder, tiffTag, undoListResp (+34 more)

### Community 192 - "watchBackend"
Cohesion: 0.25
Nodes (3): alwaysPolicy, LoadPolicy, LoadPolicyFunc

### Community 193 - "openConnect"
Cohesion: 0.62
Nodes (7): normalizeServerURL(), openConnect(), connect(), renderRecent(), showError(), recentServers(), saveRecentServers()

### Community 194 - "21.6 File operations (internal/fsapi, internal/platform, internal/finder)"
Cohesion: 0.18
Nodes (14): 21.1 Tooling (scripts), 21.6 File operations (internal/fsapi, internal/platform, internal/finder), 21.7 Window (web/static), 21.8 Verification and what moved to 1.2.0, 21.9 Strom Mind data controls (internal/mind/o_datacontrols.go, o_backup.go, internal/fsapi/mind_data.go), 21. v1.1.3 — Safety release (review of 1.1.2), Find(), find() (+6 more)

### Community 195 - "api"
Cohesion: 0.33
Nodes (5): api(), ApiError, checkRestart(), quitApp(), serverRestarted()

### Community 196 - "SaveJSON"
Cohesion: 0.10
Nodes (41): 12.1 Settings — Apple HIG, writeFileAtomicMode(), writeStreamAtomic(), cleanTemps(), syncDir(), WriteAtomic(), writeAtomic(), WriteStreamAtomic() (+33 more)

### Community 197 - "ParsePlist"
Cohesion: 0.48
Nodes (5): xmlText(), xmlValue(), plistNext(), plistText(), plistValue()

### Community 198 - "MinimalEnv"
Cohesion: 0.40
Nodes (5): buildEnv(), MinimalEnv(), TestMinimalEnv(), actEnv(), actPath()

### Community 199 - "mkicon.go"
Cohesion: 0.50
Nodes (4): BenchmarkList20k(), BenchmarkListDir20k(), makeBigDir(), TestListLargeDirUnderOneSecond()

### Community 200 - "Agents (MCP)"
Cohesion: 0.50
Nodes (4): Agents (MCP), Choose what agents can see, Set it up, What agents can do

### Community 208 - "finder/xattr_darwin.go"
Cohesion: 0.70
Nodes (4): getxattr(), mapXattrErr(), removexattr(), setxattr()

### Community 209 - "finder/xattr_linux.go"
Cohesion: 0.70
Nodes (4): getxattr(), mapXattrErr(), removexattr(), setxattr()

### Community 211 - "usage-check.sh"
Cohesion: 0.83
Nodes (3): n(), pct(), usage-check.sh script

### Community 215 - "routeMux"
Cohesion: 0.10
Nodes (15): exitErr, HTTPError, Runner, RejectedError, codedError, pickTree, treeFile, treePlace (+7 more)

## Knowledge Gaps
- **32 isolated node(s):** `.appVersion`, `.logPath`, `AVFoundation`, `Vision`, `AppIntents` (+27 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 851 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **46 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` connect `go_pkg_errors` to `Strom — Explorer-style file manager for macOS`, `mcp_filter.go`, `Visible`, `StromNotifier`, `Service`, `updateChrome`?**
  _High betweenness centrality (0.125) - this node is a cross-community bridge._
- **What connects `.appVersion`, `.logPath`, `AVFoundation` to the rest of the system?**
  _32 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `go_pkg_time` be split into smaller, more focused modules?**
  _Cohesion score 0.09973045822102426 - nodes in this community are weakly interconnected._
- **Why does `Strom — Explorer-style file manager for macOS` connect `Strom — Explorer-style file manager for macOS` to `21.6 File operations (internal/fsapi, internal/platform, internal/finder)`, `17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility`, `mind.js`, `.ServeHTTP`, `copyTree`, `4. API contract (JSON)`, `README.md`, `go_pkg_errors`, `run`, `sseWriter`?**
  _High betweenness centrality (0.090) - this node is a cross-community bridge._
- **Should `main` be split into smaller, more focused modules?**
  _Cohesion score 0.031246094238220223 - nodes in this community are weakly interconnected._
- **Why does `19.16 Frontend as built (v1.0, web UI)` connect `updateChrome` to `run`, `displayName`, `FakeOllama`, `go_pkg_errors`?**
  _High betweenness centrality (0.089) - this node is a cross-community bridge._
- **Should `RegisterExtension` be split into smaller, more focused modules?**
  _Cohesion score 0.033161290322580646 - nodes in this community are weakly interconnected._