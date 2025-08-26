package testutil

import (
	"time"
)

// MeasureOperation runs a function multiple times and returns average duration
// This is used for high-precision performance measurements in benchmarks
func MeasureOperation(fn func() error, iterations int) time.Duration {
	if iterations <= 0 {
		iterations = 1
	}

	var totalDuration time.Duration
	var successfulIterations int

	for i := 0; i < iterations; i++ {
		start := time.Now()
		err := fn()
		duration := time.Since(start)

		if err == nil {
			totalDuration += duration
			successfulIterations++
		}
	}

	if successfulIterations == 0 {
		return 0 // All iterations failed
	}

	return totalDuration / time.Duration(successfulIterations)
}

// MeasureOperationWithResults runs a function multiple times and returns detailed timing results
func MeasureOperationWithResults(fn func() error, iterations int) OperationResults {
	results := OperationResults{
		Iterations: iterations,
		Durations:  make([]time.Duration, 0, iterations),
	}

	var totalDuration time.Duration
	var minDuration = time.Hour
	var maxDuration time.Duration

	for i := 0; i < iterations; i++ {
		start := time.Now()
		err := fn()
		duration := time.Since(start)

		if err != nil {
			results.Errors++
			continue
		}

		results.Durations = append(results.Durations, duration)
		totalDuration += duration

		if duration < minDuration {
			minDuration = duration
		}
		if duration > maxDuration {
			maxDuration = duration
		}
	}

	successCount := len(results.Durations)
	if successCount > 0 {
		results.Average = totalDuration / time.Duration(successCount)
		results.Min = minDuration
		results.Max = maxDuration

		// Calculate percentiles
		sortedDurations := make([]time.Duration, len(results.Durations))
		copy(sortedDurations, results.Durations)
		sortDurations(sortedDurations)

		results.P50 = calculatePercentile(sortedDurations, 0.50)
		results.P95 = calculatePercentile(sortedDurations, 0.95)
		results.P99 = calculatePercentile(sortedDurations, 0.99)
	}

	return results
}

// OperationResults contains detailed timing results from performance measurements
type OperationResults struct {
	Iterations int
	Errors     int
	Durations  []time.Duration
	Average    time.Duration
	Min        time.Duration
	Max        time.Duration
	P50        time.Duration
	P95        time.Duration
	P99        time.Duration
}

// sortDurations sorts durations in ascending order using simple bubble sort
func sortDurations(durations []time.Duration) {
	n := len(durations)
	for i := 0; i < n-1; i++ {
		for j := 0; j < n-i-1; j++ {
			if durations[j] > durations[j+1] {
				durations[j], durations[j+1] = durations[j+1], durations[j]
			}
		}
	}
}

// calculatePercentile calculates the given percentile from sorted duration slice
func calculatePercentile(sortedDurations []time.Duration, percentile float64) time.Duration {
	if len(sortedDurations) == 0 {
		return 0
	}

	index := int(float64(len(sortedDurations)) * percentile)
	if index >= len(sortedDurations) {
		index = len(sortedDurations) - 1
	}

	return sortedDurations[index]
}

// BenchmarkOptions configures benchmark execution
type BenchmarkOptions struct {
	Iterations    int
	WarmupRounds  int
	Concurrency   int
	Duration      time.Duration
}

// DefaultBenchmarkOptions provides sensible defaults for performance testing
func DefaultBenchmarkOptions() BenchmarkOptions {
	return BenchmarkOptions{
		Iterations:   1000,
		WarmupRounds: 100,
		Concurrency:  1,
		Duration:     0, // Run for iterations, not time
	}
}

// TimedBenchmark runs a benchmark with configurable options
func TimedBenchmark(fn func() error, options BenchmarkOptions) OperationResults {
	// Warmup phase
	for i := 0; i < options.WarmupRounds; i++ {
		fn() // Ignore errors during warmup
	}

	// Main benchmark
	if options.Duration > 0 {
		return runDurationBasedBenchmark(fn, options)
	} else {
		return MeasureOperationWithResults(fn, options.Iterations)
	}
}

// runDurationBasedBenchmark runs for a specific duration rather than iteration count
func runDurationBasedBenchmark(fn func() error, options BenchmarkOptions) OperationResults {
	results := OperationResults{
		Durations: make([]time.Duration, 0, 1000), // Pre-allocate reasonable capacity
	}

	startTime := time.Now()
	endTime := startTime.Add(options.Duration)

	var totalDuration time.Duration
	var minDuration = time.Hour
	var maxDuration time.Duration

	for time.Now().Before(endTime) {
		iterStart := time.Now()
		err := fn()
		duration := time.Since(iterStart)

		results.Iterations++

		if err != nil {
			results.Errors++
			continue
		}

		results.Durations = append(results.Durations, duration)
		totalDuration += duration

		if duration < minDuration {
			minDuration = duration
		}
		if duration > maxDuration {
			maxDuration = duration
		}
	}

	successCount := len(results.Durations)
	if successCount > 0 {
		results.Average = totalDuration / time.Duration(successCount)
		results.Min = minDuration
		results.Max = maxDuration

		// Calculate percentiles
		sortedDurations := make([]time.Duration, len(results.Durations))
		copy(sortedDurations, results.Durations)
		sortDurations(sortedDurations)

		results.P50 = calculatePercentile(sortedDurations, 0.50)
		results.P95 = calculatePercentile(sortedDurations, 0.95)
		results.P99 = calculatePercentile(sortedDurations, 0.99)
	}

	return results
}

// CompareResults compares two operation results and returns performance delta
type PerformanceComparison struct {
	BaselineResults OperationResults
	CurrentResults  OperationResults
	
	AverageImprovement time.Duration // Positive means current is faster
	P99Improvement     time.Duration
	ImprovementRatio   float64       // <1.0 means current is faster
	Regression         bool          // True if performance regressed
}

// ComparePerformance compares two benchmark results
func ComparePerformance(baseline, current OperationResults, regressionThreshold float64) PerformanceComparison {
	comparison := PerformanceComparison{
		BaselineResults: baseline,
		CurrentResults:  current,
	}

	if baseline.Average > 0 {
		comparison.AverageImprovement = baseline.Average - current.Average
		comparison.ImprovementRatio = float64(current.Average) / float64(baseline.Average)
	}

	if baseline.P99 > 0 {
		comparison.P99Improvement = baseline.P99 - current.P99
	}

	// Check for regression (performance got worse by more than threshold)
	if comparison.ImprovementRatio > (1.0 + regressionThreshold) {
		comparison.Regression = true
	}

	return comparison
}