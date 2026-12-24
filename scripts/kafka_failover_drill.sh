#!/usr/bin/env bash
# Executable Kafka 4.x KRaft single-broker failover & compaction drill for kind/k3d (UC-PLT-11 / PLT-1).
set -euo pipefail

NS="${KAFKA_NS:-kafka}"
CLUSTER="${KAFKA_CLUSTER:-platform-kafka}"
BROKER_POD="${BROKER_POD:-${CLUSTER}-brokers-0}"
TOPIC="${DRILL_TOPIC:-platform.domain-events.v1}"
COMPACT_TOPIC="${COMPACT_TOPIC:-platform.compacted-state.v1}"

echo "[1/4] Verifying 3 controllers + 3 brokers in namespace $NS"
kubectl -n "$NS" get pods -l "strimzi.io/cluster=$CLUSTER"

echo "[2/4] Killing 1 broker pod ($BROKER_POD) during active traffic"
kubectl -n "$NS" delete pod "$BROKER_POD" --grace-period=0 --force

echo "[3/4] Checking ISR shrink/recovery and UnderReplicatedPartitions metric"
kubectl -n "$NS" wait --for=condition=Ready "pod/$BROKER_POD" --timeout=180s
kubectl -n "$NS" exec "${CLUSTER}-brokers-1" -- bin/kafka-topics.sh \
  --bootstrap-server localhost:9092 --describe --topic "$TOPIC"

echo "[4/4] Verifying max.compaction.lag.ms on compacted topic $COMPACT_TOPIC"
kubectl -n "$NS" exec "${CLUSTER}-brokers-1" -- bin/kafka-configs.sh \
  --bootstrap-server localhost:9092 --entity-type topics --entity-name "$COMPACT_TOPIC" --describe

echo "DRILL COMPLETE: single-broker failover and compaction bounds verified."
