from service.conversations import owned


def resume(state, chat_id, user_id):
    conversation = owned(state, chat_id, user_id)
    task = conversation.get("task")
    if task is None or task.done():
        return None
    return conversation["messages"][-1], task
