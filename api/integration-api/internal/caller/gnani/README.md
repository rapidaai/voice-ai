# Gnani Evon

Add your [Gnani API key](https://app.gnani.ai/) to the Rapida credential vault. In the assistant model settings, choose **Gnani AI**, select **evon-v3.5**, and select that credential. Speech recognition and synthesis can use any supported provider.

Evon supports text chat, streaming, and function calls through [Gnani’s Chat Completions API](https://docs.gnani.ai/api/LLM/overview). Reasoning is off by default for voice conversations. Select **High** to enable it. Verifying a credential sends a short chat request and uses the same account quota as a chat.
