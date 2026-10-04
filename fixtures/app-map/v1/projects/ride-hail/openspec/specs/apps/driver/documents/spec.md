<!-- stele: spec v1 -->
# documents Specification

## Purpose

Collect the documents a driver needs and show the checking status.

## Requirements

### Requirement: Submit documents
Verification-ID: req.appsdriverdocuments.19f61d100396

The driver app SHALL let a driver add the required documents and submit them for review.

#### Scenario: Submit for review
Verification-ID: scn.appsdriverdocuments.fc0748320bed

- **WHEN** a driver adds every required document and submits
- **THEN** the verification status screen shows the review in progress

### Requirement: Show the verification status
Verification-ID: req.appsdriverdocuments.48caa0e3745d

The driver app SHALL show how far the review of a driver's documents has come.

#### Scenario: Follow the review
Verification-ID: scn.appsdriverdocuments.e0fa726378a5

- **WHEN** a driver opens the verification status
- **THEN** the finished and the open steps are listed
