"""Conversation ownership shared by API services."""
from errors import ServiceError


def owned(state, chat_id, user_id):
    conversation = state.conversations.get(chat_id)
    if conversation is None or conversation["user_id"] != user_id:
        raise ServiceError(404, "Conversation not found.")
    return conversation
