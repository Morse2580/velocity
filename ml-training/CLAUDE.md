# claude.md - ML Training Pipeline (`/ml-training`)

## Component Purpose
Python-based model training pipeline that produces lightweight ONNX models for in-process fraud detection with ≤3ms inference time.

## Training Architecture

### Pipeline Overview
```python
# /ml-training/pipeline/train.py
class FraudModelPipeline:
    def __init__(self, config: TrainingConfig):
        self.config = config
        self.feature_store = FeatureStore(config.feature_store_config)
        self.model_registry = ModelRegistry(config.registry_config)
        
    def run_training(self) -> TrainingResult:
        # 1. Extract features from transaction data
        features, labels = self.extract_features()
        
        # 2. Train lightweight model
        model = self.train_model(features, labels)
        
        # 3. Convert to ONNX format
        onnx_model = self.convert_to_onnx(model)
        
        # 4. Validate inference performance
        self.validate_performance(onnx_model)
        
        # 5. Generate deployment artifacts
        return self.package_model(onnx_model)
```

### Model Constraints & Requirements
```yaml
# /ml-training/config/model_constraints.yaml
performance:
  inference_time_p99_ms: 3     # Hard requirement
  model_size_mb_max: 10        # ONNX file size limit
  feature_count_max: 64        # Feature vector size limit
  
algorithms:
  preferred: ["xgboost", "lightgbm"]  # Tree-based for speed
  acceptable: ["logistic_regression"]  # Linear models as backup
  forbidden: ["neural_networks"]       # Too slow for our use case
  
validation:
  test_set_size: 0.2
  time_split: true             # Use temporal splits, not random
  min_auc: 0.75               # Minimum model performance
  max_false_positive_rate: 0.05
```

## Feature Engineering

### Core Feature Categories
```python
# /ml-training/features/feature_builder.py
class FeatureBuilder:
    def build_features(self, transaction_data: pd.DataFrame) -> pd.DataFrame:
        features = pd.DataFrame()
        
        # 1. Transaction features (8-12 features)
        features = self._add_transaction_features(features, transaction_data)
        
        # 2. Account velocity features (12-16 features)  
        features = self._add_velocity_features(features, transaction_data)
        
        # 3. Contextual features (8-12 features)
        features = self._add_contextual_features(features, transaction_data)
        
        # 4. Derived features (8-16 features)
        features = self._add_derived_features(features, transaction_data)
        
        return features
        
    def _add_transaction_features(self, features: pd.DataFrame, data: pd.DataFrame) -> pd.DataFrame:
        # Amount-based features
        features['amount_log'] = np.log1p(data['amount'])
        features['amount_zscore'] = (data['amount'] - data['amount'].mean()) / data['amount'].std()
        
        # Time-based features  
        features['hour_of_day'] = data['timestamp'].dt.hour
        features['day_of_week'] = data['timestamp'].dt.dayofweek
        features['is_weekend'] = (data['timestamp'].dt.dayofweek >= 5).astype(int)
        
        # Merchant features
        features['mcc_risk_score'] = data['mcc'].map(self.mcc_risk_mapping)
        
        return features
```

### Feature Validation
```python
class FeatureValidator:
    def validate_feature_set(self, features: pd.DataFrame) -> ValidationResult:
        issues = []
        
        # Check feature count limit
        if len(features.columns) > 64:
            issues.append(f"Too many features: {len(features.columns)} > 64")
            
        # Check for missing values
        missing_pct = features.isnull().mean()
        high_missing = missing_pct[missing_pct > 0.10]
        if not high_missing.empty:
            issues.append(f"Features with >10% missing: {list(high_missing.index)}")
            
        # Check feature stability (avoid data leakage)
        unstable_features = self._detect_unstable_features(features)
        if unstable_features:
            issues.append(f"Unstable features detected: {unstable_features}")
            
        return ValidationResult(valid=len(issues)==0, issues=issues)
```

## Model Training

### XGBoost Training
```python
# /ml-training/models/xgboost_trainer.py
class XGBoostTrainer:
    def __init__(self, config: XGBoostConfig):
        self.config = config
        
    def train(self, X_train: pd.DataFrame, y_train: pd.Series) -> xgb.Booster:
        # Optimized for speed and small model size
        params = {
            'objective': 'binary:logistic',
            'max_depth': 6,           # Shallow trees for speed
            'n_estimators': 100,      # Fewer trees for smaller model
            'learning_rate': 0.1,
            'subsample': 0.8,
            'colsample_bytree': 0.8,
            'random_state': 42,
            'n_jobs': -1,
        }
        
        model = xgb.XGBClassifier(**params)
        model.fit(X_train, y_train)
        
        return model
        
    def optimize_for_inference(self, model: xgb.Booster) -> xgb.Booster:
        # Prune trees to reduce inference time
        pruned_model = self._prune_trees(model, max_depth=4)
        
        # Quantize weights to reduce model size
        quantized_model = self._quantize_weights(pruned_model)
        
        return quantized_model
```

### Model Evaluation
```python
class ModelEvaluator:
    def evaluate_model(self, model, X_test: pd.DataFrame, y_test: pd.Series) -> EvaluationResult:
        y_pred_proba = model.predict_proba(X_test)[:, 1]
        
        # Business metrics
        auc = roc_auc_score(y_test, y_pred_proba)
        
        # Find optimal threshold balancing precision/recall
        optimal_threshold = self._find_optimal_threshold(y_test, y_pred_proba)
        
        y_pred = (y_pred_proba >= optimal_threshold).astype(int)
        precision = precision_score(y_test, y_pred)
        recall = recall_score(y_test, y_pred)
        f1 = f1_score(y_test, y_pred)
        
        return EvaluationResult(
            auc=auc,
            precision=precision,
            recall=recall,
            f1=f1,
            optimal_threshold=optimal_threshold
        )
```

## ONNX Conversion

### Model Conversion Pipeline  
```python
# /ml-training/conversion/onnx_converter.py
import onnx
import onnxruntime as ort
from skl2onnx import convert_sklearn

class ONNXConverter:
    def convert_xgboost_to_onnx(self, model: xgb.Booster, feature_names: List[str]) -> bytes:
        # Convert XGBoost to ONNX
        initial_type = [('float_input', FloatTensorType([None, len(feature_names)]))]
        
        onnx_model = convert_sklearn(
            model, 
            initial_types=initial_type,
            target_opset=11  # Use stable opset version
        )
        
        # Validate conversion worked correctly
        self._validate_conversion(model, onnx_model, feature_names)
        
        return onnx_model.SerializeToString()
        
    def _validate_conversion(self, original_model, onnx_model, feature_names: List[str]):
        # Test with sample data
        X_sample = np.random.rand(10, len(feature_names)).astype(np.float32)
        
        # Original model predictions
        original_pred = original_model.predict_proba(X_sample)[:, 1]
        
        # ONNX model predictions
        sess = ort.InferenceSession(onnx_model.SerializeToString())
        onnx_pred = sess.run(None, {'float_input': X_sample})[1]
        
        # Verify predictions match (within tolerance)
        np.testing.assert_allclose(original_pred, onnx_pred, rtol=1e-5)
```

### Performance Validation
```python
class PerformanceValidator:
    def validate_inference_speed(self, onnx_model_bytes: bytes, feature_count: int) -> ValidationResult:
        # Load ONNX model
        sess = ort.InferenceSession(onnx_model_bytes)
        
        # Prepare test data
        X_test = np.random.rand(1000, feature_count).astype(np.float32)
        
        # Warm up
        for _ in range(10):
            sess.run(None, {'float_input': X_test[:1]})
            
        # Measure inference time
        times = []
        for i in range(1000):
            start = time.perf_counter()
            sess.run(None, {'float_input': X_test[i:i+1]})
            times.append(time.perf_counter() - start)
            
        p99_time_ms = np.percentile(times, 99) * 1000
        
        return ValidationResult(
            valid=p99_time_ms <= 3.0,  # 3ms requirement
            p99_latency_ms=p99_time_ms,
            mean_latency_ms=np.mean(times) * 1000
        )
```

## Model Packaging & Deployment

### Manifest Generation
```python
# /ml-training/packaging/model_packager.py
class ModelPackager:
    def package_model(self, onnx_model: bytes, evaluation: EvaluationResult, 
                     feature_names: List[str]) -> ModelPackage:
        
        # Generate model hash
        model_hash = hashlib.sha256(onnx_model).hexdigest()
        
        # Create manifest
        manifest = {
            "version": f"v1.{int(time.time())}",  # Timestamp-based versioning
            "sha256": model_hash,
            "created_at": datetime.utcnow().isoformat(),
            "features": feature_names,
            "performance": {
                "auc": evaluation.auc,
                "precision": evaluation.precision,
                "recall": evaluation.recall,
                "f1_score": evaluation.f1
            },
            "thresholds": {
                "approve_threshold": 0.1,     # Low risk -> APPROVE
                "review_threshold": evaluation.optimal_threshold,  # Med risk -> REVIEW
                # Above review_threshold -> DECLINE (high risk)
            },
            "model_constraints": {
                "max_inference_ms": 3,
                "feature_count": len(feature_names),
                "model_size_bytes": len(onnx_model)
            }
        }
        
        return ModelPackage(
            onnx_model=onnx_model,
            manifest=manifest,
            version=manifest["version"]
        )
```

### Deployment Artifacts
```python
def create_deployment_artifacts(package: ModelPackage, output_dir: str):
    model_dir = f"{output_dir}/fraud_model_{package.version}"
    os.makedirs(model_dir, exist_ok=True)
    
    # Save ONNX model
    with open(f"{model_dir}/model.onnx", "wb") as f:
        f.write(package.onnx_model)
        
    # Save manifest
    with open(f"{model_dir}/manifest.json", "w") as f:
        json.dump(package.manifest, f, indent=2)
        
    # Generate feature importance report
    feature_importance = generate_feature_importance_report(package)
    with open(f"{model_dir}/feature_importance.json", "w") as f:
        json.dump(feature_importance, f, indent=2)
        
    print(f"✅ Model artifacts created in {model_dir}")
```

## Training Automation

### CI/CD Pipeline
```yaml
# /ml-training/.github/workflows/model-training.yml
name: Model Training Pipeline

on:
  schedule:
    - cron: '0 2 * * 0'  # Weekly training on Sunday 2 AM
  workflow_dispatch:     # Manual trigger

jobs:
  train-model:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v3
      
      - name: Setup Python
        uses: actions/setup-python@v4
        with:
          python-version: '3.12'
          
      - name: Install dependencies
        run: pip install -r ml-training/requirements.txt
        
      - name: Run training pipeline
        run: python ml-training/pipeline/train.py --config config/production.yaml
        
      - name: Validate model performance
        run: python ml-training/validation/validate_model.py
        
      - name: Upload model artifacts
        if: success()
        run: aws s3 cp models/ s3://payments-models/ --recursive
```

### Monitoring & Alerting
```python
# /ml-training/monitoring/model_monitor.py
class ModelMonitor:
    def monitor_model_drift(self, current_features: pd.DataFrame, 
                          baseline_features: pd.DataFrame) -> DriftReport:
        
        drift_scores = {}
        
        for feature in current_features.columns:
            # Calculate KS statistic for distribution drift
            ks_stat, p_value = ks_2samp(
                baseline_features[feature].dropna(),
                current_features[feature].dropna()
            )
            
            drift_scores[feature] = {
                'ks_statistic': ks_stat,
                'p_value': p_value,
                'drift_detected': p_value < 0.05  # Significant drift
            }
            
        return DriftReport(drift_scores)
```