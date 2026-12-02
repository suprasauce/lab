from errors import ServiceError


def list_history(state, user_id, limit=20, starting_after=None, ending_before=None):
    if starting_after and ending_before:
        raise ServiceError(400, "Provide only one history cursor.")
    chats = sorted((c for c in state.conversations.values() if c["user_id"] == user_id),
                   key=lambda c: c["createdAt"], reverse=True)
    cursor = starting_after or ending_before
    if cursor:
        index = next((i for i, c in enumerate(chats) if c["id"] == cursor), None)
        if index is None:
            raise ServiceError(404, "Conversation not found.")
        chats = chats[index + 1:] if starting_after else chats[:index]
    return {"chats": [{k: c[k] for k in ("id", "title", "createdAt", "visibility")}
                      for c in chats[:limit]], "hasMore": len(chats) > limit}
