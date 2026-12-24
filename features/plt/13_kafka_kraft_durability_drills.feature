@UC-PLT-11 @PLT-FS-06 @PLT-F13 @PLT-1
Feature: Kafka 4.x KRaft Durability Profile and Failover Drills
  As the Platform Engineering team
  I want a 3-broker + 3-controller Kafka 4.x KRaft cluster on Kubernetes with strict durability defaults, URP alerting, KIP-848 consumer protocol, bounded tombstone compaction, and pinned version ADRs
  So that event-driven banking and EV services survive single-broker failures with zero data loss

  @UC-PLT-11 @PLT-FS-06 @PLT-F13 @PLT-1 @p0 @topology
  Scenario: Cluster runs 3 brokers and 3 dedicated KRaft controllers with durability defaults
    Given the Strimzi Kafka 4.x KRaft manifests under "k8s/kafka/"
    When the cluster topology and broker configuration are validated
    Then there are 3 dedicated KRaft controller nodes and 3 broker nodes
    And default.replication.factor is 3 and min.insync.replicas is 2
    And unclean.leader.election.enable is false and auto.create.topics.enable is false
    And rack awareness is configured on "topology.kubernetes.io/zone"

  @UC-PLT-11 @PLT-FS-06 @PLT-F13 @PLT-1 @p0 @durability
  Scenario: Producer and consumer durability profiles enforce acks=all, idempotence, and KIP-848
    Given the client durability profile "k8s/kafka/client-durability-profile.yaml"
    When the producer and consumer properties are validated
    Then producer acks is "all" and enable.idempotence is true
    And consumer group.protocol is "consumer" (KIP-848) with static group.instance.id

  @UC-PLT-11 @PLT-FS-06 @PLT-F13 @PLT-1 @p0 @drill
  Scenario: Single-broker failover drill keeps producers and consumers running and fires URP alert
    Given a healthy 3-broker Kafka 4.x KRaft cluster with RF=3 and min.insync.replicas=2
    When 1 broker is killed during active produce/consume traffic
    Then producers and consumers continue without data loss
    And ISR shrinks from 3 to 2 and recovers to 3 when the broker returns
    And the Prometheus UnderReplicatedPartitions alert fires while ISR < 3

  @UC-PLT-11 @PLT-FS-06 @PLT-F13 @PLT-1 @p0 @compaction
  Scenario: Compacted topics enforce max.compaction.lag.ms for quiet-topic tombstones
    Given the compacted topic manifest "k8s/kafka/kafka-topics.yaml"
    When the topic compaction settings are validated
    Then cleanup.policy is "compact" and max.compaction.lag.ms is set to a bounded duration

  @UC-PLT-11 @PLT-FS-06 @PLT-F13 @PLT-1 @p0 @adr
  Scenario: Compatibility matrix, Spring Boot 4.x OSS window, and outbox pilot decisions are recorded
    Given the platform ADR directory "docs/adr/"
    When ADRs 0008, 0009, and 0012 are validated
    Then ADR-0008 records the Kafka vs Postgres-outbox pilot decision
    And ADR-0009 pins compatible Strimzi, Kafka 4.x, client, and Spring Modulith versions plus KIP-848 rationale
    And ADR-0012 pins Spring Boot 4.x on Java 25 LTS and confirms its OSS support window
