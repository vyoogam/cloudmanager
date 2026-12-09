#!/usr/bin/env bash

# Exit immediately if a command exits with a non-zero status
set -e

# --- CONFIGURATION ---
# Replace with your actual GCP Project ID if not already set in gcloud config
PROJECT_ID=$(gcloud config get-value project)
SSH_KEY_FILE="$HOME/.ssh/id_rsa.pub"
# Specify the username the SSH key belongs to (defaults to current local user)
SSH_USER=srivathsan
# ---------------------

# 1. Ensure the SSH key file exists
if [ ! -f "$SSH_KEY_FILE" ]; then
    echo "Error: SSH public key not found at $SSH_KEY_FILE"
    echo "Please generate one using 'ssh-keygen' or update the path in the script."
    exit 1
fi

echo "Using Project ID: $PROJECT_ID"
echo "Target SSH User:  $SSH_USER"

# 2. Read the local public key
PUBLIC_KEY_CONTENT=$(cat "$SSH_KEY_FILE")

# 3. Create a temporary file to manage metadata merge
TEMP_META_FILE=$(mktemp)
trap 'rm -f "$TEMP_META_FILE"' EXIT

# 4. Fetch existing project metadata keys to avoid overwriting other users' keys
echo "Fetching existing project SSH keys..."
gcloud compute project-info describe \
    --project="$PROJECT_ID" \
    --format="value(commonInstanceMetadata.items.ssh-keys)" > "$TEMP_META_FILE"

# 5. Format the new key entry (Format: username:ssh-key-content)
NEW_KEY_ENTRY="$SSH_USER:$PUBLIC_KEY_CONTENT"

# Check if the key already exists in the metadata file
if grep -qF "$PUBLIC_KEY_CONTENT" "$TEMP_META_FILE"; then
    echo "This exact SSH key is already present in the project metadata. Exiting."
    exit 0
fi

# Append the new key to the temporary file
# (Ensuring a newline if the file wasn't empty)
if [ -s "$TEMP_META_FILE" ]; then
    echo "" >> "$TEMP_META_FILE"
fi
echo "$NEW_KEY_ENTRY" >> "$TEMP_META_FILE"

# 6. Push the updated keys back to GCP project metadata
echo "Uploading updated SSH keys to project metadata..."
gcloud compute project-info add-metadata \
    --project="$PROJECT_ID" \
    --metadata-from-file=ssh-keys="$TEMP_META_FILE"

echo "Success! The SSH key has been propagated project-wide."
echo "OS Login / Guest Attributes will sync this to all instances shortly."
