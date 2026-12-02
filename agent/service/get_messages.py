from service.conversations import owned


def get_messages(state, chat_id, user_id):
    conversation = owned(state, chat_id, user_id)
    return {"messages": conversation["messages"], "visibility": "private", "isReadonly": False}
