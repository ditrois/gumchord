package commands

import laravel "go.laravel.com"

var All = []laravel.Command{&CheckWriters{}, &ImportCatalogue{}, &CreateAdmin{}, &SyncCharts{}, &ImportSpotifyChartTotals{}, &SyncSpotifyChartTotals{}, &SurveySpotifyChordReferences{}, &BackfillLanguages{}, &PlanPublications{}, &RunPublications{}, &PublicationState{}, &FetchChordReferences{}, &SurveyChordResearch{}, &StageChordResearch{}, &SyncChordTasks{}, &ChordContributorAccess{}}
