#!/bin/bash
O=/tmp/claude-0/s/468649698126/scratchpad/ordinary-evening
export TMPDIR=$O/tmp LM_REQUIRE_FFMPEG=1
unset LOCALMEDIA_FFMPEG LOCALMEDIA_FFPROBE
cd $O/new/internal/hls
r() { echo "== $1 start $(date -u +%T)"; $O/bin/hls-new.test -test.v -test.timeout 12m -test.run "$2" > $O/logs/611-$1.log 2>&1; echo "== $1 exit $? $(date -u +%T): pass $(grep -c '^--- PASS' $O/logs/611-$1.log) fail $(grep -c '^--- FAIL' $O/logs/611-$1.log) skip $(grep -c '^--- SKIP' $O/logs/611-$1.log)"; }
r three '^(TestEveryChunkBeginsWhereTheListSays|TestAClipTrimmedWithoutReencodingHasNoTimeBelowZero|TestJumpingToWhereTheSoundHasEnded)$'
r cuts '^(TestRepackagingKeepsPictureAndSoundUntouched|TestSoundIsConvertedAndPictureStillUntouched|TestAACSoundFromMPEGTSIsPassedThrough|TestCutsAreFound.*|TestThePlainListForARecordingStartsWhereItsClockDoes|TestAFilmThatCannotBeCutIsNotGivenAListAsIfItCould|TestAFragmentIsFiledByWhenItsKeyFrameIsShown|TestJumpingAheadAndBack|TestNothingIsLeftRunningOrOnDisk)$'
r many '^(TestTwoViewersOfOneConvertedFilm|TestConvertedFilmsHammeredFromAllSides|TestHammeredFromAllSidesNothingIsLeftBehind|TestAStormOfJumpsOnAConvertedFilm|TestEveryConvertedChunkBeginsWhereTheListSays|TestPressingPlay.*|TestASecondJumpDuringARestartIsAnswered)$'
r sound '^(TestAFilmOpenedWhereItsSoundHasEnded|TestAJumpIntoAPauseOfTheSound|TestAConvert.*|TestAJump.*|TestAFilm.*|TestSound.*|TestADisk.*|TestAPause.*|TestAPlace.*|TestNoChunk.*)$'
