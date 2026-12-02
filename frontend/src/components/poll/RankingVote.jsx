import { useEffect, useState } from 'react'
import { useAuth } from '../../hooks/useAuth'
import {
  DndContext,
  PointerSensor,
  TouchSensor,
  KeyboardSensor,
  closestCenter,
  useSensor,
  useSensors,
} from '@dnd-kit/core'
import {
  SortableContext,
  arrayMove,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'

function SortableRankItem({ id, rank, label }) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id,
  })

  const style = {
    transform: CSS.Transform.toString(transform),
    transition,
  }

  return (
    <div
      ref={setNodeRef}
      style={style}
      className={`rank-item ${isDragging ? 'dragging' : ''}`}
      aria-label={`${label}, rank ${rank}. Press Space to reorder.`}
      {...attributes}
      {...listeners}
    >
      <span className="rank-num">{rank}</span>
      <span className="rank-label">{label}</span>
      <span className="rank-handle" aria-hidden="true">
        ⋮⋮
      </span>
    </div>
  )
}

export default function RankingVote({
  poll,
  initialSelection = [],
  submitting,
  onSubmit,
  onValidityChange,
}) {
  const options = poll.options || []
  const defaultOrder = options.map((_, i) => i)
  const [order, setOrder] = useState(() =>
    initialSelection.length === options.length ? initialSelection : defaultOrder,
  )
  const { isAuthenticated } = useAuth()
  const requireNames = Boolean(poll.settings?.require_names) && !isAuthenticated
  const [name, setName] = useState('')

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 120, tolerance: 5 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  )

  function handleDragEnd(event) {
    const { active, over } = event
    if (!over || active.id === over.id) return
    const oldIndex = order.indexOf(Number(active.id))
    const newIndex = order.indexOf(Number(over.id))
    if (oldIndex !== -1 && newIndex !== -1) {
      setOrder((prev) => arrayMove(prev, oldIndex, newIndex))
    }
  }

  const nameValid = !requireNames || (name.trim().length >= 2 && name.trim().length <= 40)
  const valid = order.length === options.length && nameValid

  useEffect(() => {
    onValidityChange?.(valid)
  }, [valid, onValidityChange])

  function handleSubmit(e) {
    e.preventDefault()
    if (!valid || submitting) return
    onSubmit({
      selection: order,
      name: requireNames ? name.trim() : undefined,
    })
  }

  return (
    <form id="poll-vote-form" className="vote-form" onSubmit={handleSubmit}>
      {requireNames && (
        <div className="vote-name-field">
          <label className="field-label" htmlFor="voter-name">
            Your name
          </label>
          <input
            id="voter-name"
            className="input"
            type="text"
            maxLength={40}
            placeholder="Enter your name (2–40 characters)"
            value={name}
            onChange={(e) => setName(e.target.value)}
            required
          />
        </div>
      )}

      <div className="rank-hint">Drag or use Space + Arrow keys to reorder (1 = best)</div>

      <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={handleDragEnd}>
        <SortableContext items={order.map(String)} strategy={verticalListSortingStrategy}>
          <div className="rank-list">
            {order.map((optIdx, pos) => (
              <SortableRankItem
                key={optIdx}
                id={String(optIdx)}
                rank={pos + 1}
                label={options[optIdx]?.label || `Option ${optIdx + 1}`}
              />
            ))}
          </div>
        </SortableContext>
      </DndContext>
    </form>
  )
}
